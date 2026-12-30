#!/usr/bin/env python3
"""Exercise an isolated MewBox instance using two private HTTP proxy fixtures.

Accept the notice in the panel first. Only for a disposable isolated instance,
set MEWBOX_TEST_INSTALL=1 to exercise the first-use confirmation in this test.
Export ADMIN_PASSWORD. For new Docker accounts also export ADMIN_USERNAME.
Only MEWBOX_TEST_INSTALL=1 may initialize an empty Docker instance. Then run:
    python3 scripts/test-live.py http://127.0.0.1:18080 17890 \
        http://172.18.0.2:9000 http://172.18.0.2:9001

Each fixture must support CONNECT and return A or B for http://origin.example/test.
Probe HTTP, CONNECT and SOCKS5 without credentials by default. On a fresh
MEWBOX_TEST_INSTALL=1 fixture, also enable proxy authentication, change the
password, reuse it and disable authentication before the restart tests.
Run again with VERIFY_RESTART=1 after restarting the service to check restoration
without changing the configuration. Optional sequence on the same fixture:
VERIFY_RESTART=stop, restart, VERIFY_RESTART=1, VERIFY_RESTART=disable, restart,
VERIFY_RESTART=off. No environment proxies or redirects are used.
"""
import base64
import http.client
import http.cookies
import ipaddress
import json
import os
import secrets
import socket
import sys
from urllib.parse import urlsplit

PROFILE = "MewBox live test"
CANARY = "fixture-only-redaction-check"
ORIGIN = "origin.example"
TIMEOUT = 10
PRIVATE = [ipaddress.ip_network(cidr) for cidr in
           ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7")]


class Failure(Exception):
    pass


def check(condition, message):
    if not condition:
        raise Failure(message)


def endpoint(raw, panel=False):
    u = urlsplit(raw)
    check(u.scheme == "http" and u.username is None and u.hostname and u.port
          and u.path in ("", "/") and not u.query and not u.fragment,
          "需要包含 IP 和端口的 HTTP 地址")
    ip = ipaddress.ip_address(u.hostname)
    check("%" not in u.hostname and (ip.is_loopback if panel else any(ip in n for n in PRIVATE)),
          "面板必须使用本机回环 IP，测试节点必须使用私网 IP")
    return str(ip), u.port


def redacted(value, sensitive):
    if isinstance(value, dict):
        for key, item in value.items():
            check(key.lower() not in {"password", "proxypassword", "username", "secret", "server",
                                      "yaml", "url", "token", "authentication"},
                  "公开响应包含私有字段")
            redacted(item, sensitive)
    elif isinstance(value, list):
        for item in value:
            redacted(item, sensitive)
    elif isinstance(value, str):
        check(not any(secret in value for secret in sensitive), "公开响应泄漏凭据")


class Session:
    def __init__(self, address, sensitive):
        self.address = address
        self.sensitive = sensitive
        self.token = ""

    def api(self, route, body=None, expected=200):
        headers = {"X-MewBox": "panel", "Content-Type": "application/json"}
        if self.token:
            headers["Cookie"] = "mewbox_session=" + self.token
        conn = http.client.HTTPConnection(*self.address, timeout=45)
        try:
            data = None if body is None else json.dumps(body).encode()
            conn.request("GET" if body is None else "POST", "/api/" + route, data, headers)
            with conn.getresponse() as response:
                label = route if route != "action" else body.get("action","action")
                check(response.status == expected,
                      f"{label} 预期 HTTP {expected}，实际 {response.status}")
                check(response.getheader("Cache-Control") == "no-store", "响应可被缓存")
                if route in {"login", "setup"}:
                    cookie = http.cookies.SimpleCookie(response.getheader("Set-Cookie", ""))
                    token = cookie.get("mewbox_session")
                    check(token and token.value and token["httponly"] and
                          token["samesite"].lower() == "strict", "登录会话 Cookie 无效")
                    self.token = token.value
                    self.sensitive.add(self.token)
                result = json.load(response)
                redacted(result, self.sensitive)
                return result
        finally:
            conn.close()

    def login(self, admin, install=False):
        state = self.api("session")
        credentials = {"password": admin}
        if state.get("usernameRequired"):
            name = os.getenv("ADMIN_USERNAME")
            check(name, "请设置 ADMIN_USERNAME")
            self.sensitive.add(name)
            credentials["username"] = name
        if state.get("setupRequired"):
            check(install, "仅允许在全新、隔离的测试实例中创建管理员")
            return self.api("setup", credentials)
        return self.api("login", credentials)

    def change(self, previous, action, **fields):
        result = self.api("action", dict(revision=previous["revision"], action=action, **fields))
        check(result["revision"] == previous["revision"] + 1, "配置版本未递增")
        return result


def check_body(response, want):
    check(response.status == 200, f"代理请求返回 HTTP {response.status}")
    check(response.read(64).strip() == want.encode(), f"出口与预期节点 {want} 不一致")


def http_get(proxy, want, *, tunnel=False, password=None):
    headers = {"Host": ORIGIN, "Connection": "close"}
    auth = {}
    if password is not None:
        token = base64.b64encode(("nas:" + password).encode()).decode("ascii")
        auth["Proxy-Authorization"] = "Basic " + token
    conn = http.client.HTTPConnection(*proxy, timeout=TIMEOUT)
    try:
        if tunnel and want is None:
            # Inspect a negative CONNECT response directly. set_tunnel()
            # raises an opaque exception for every non-200 response.
            conn.request("CONNECT", f"{ORIGIN}:80", headers={**headers, **auth})
        elif tunnel:
            conn.set_tunnel(ORIGIN, 80, headers=auth)
            conn.request("GET", "/test", headers=headers)
        else:
            conn.request("GET", f"http://{ORIGIN}/test", headers={**headers, **auth})
        with conn.getresponse() as response:
            if want is None:
                check(response.status in (403, 407), "HTTP 未拒绝未认证的请求")
            else:
                check_body(response, want)
    finally:
        conn.close()


def read_exact(sock, count):
    data = bytearray()
    while len(data) < count:
        block = sock.recv(count - len(data))
        check(block, "SOCKS5 应答提前结束")
        data.extend(block)
    return bytes(data)


def sized(value):
    data = value.encode()
    return bytes([len(data)]) + data


def socks_get(proxy, want, *, password=None):
    with socket.create_connection(proxy, timeout=TIMEOUT) as sock:
        if password is None:
            sock.sendall(b"\x05\x01\x00")
            method = read_exact(sock, 2)
            if want is None:
                check(method in (b"\x05\x02", b"\x05\xff"), "SOCKS5 未拒绝无密码连接")
                return
            check(method == b"\x05\x00", "SOCKS5 未接受免认证连接")
        else:
            sock.sendall(b"\x05\x02\x00\x02")
            check(read_exact(sock, 2) == b"\x05\x02", "SOCKS5 未要求密码认证")
            sock.sendall(b"\x01" + sized("nas") + sized(password))
            reply = read_exact(sock, 2)
            check(reply[0] == 1, "SOCKS5 认证应答异常")
            if want is None:
                check(reply[1] != 0, "SOCKS5 接受了错误密码")
                return
            check(reply[1] == 0, "SOCKS5 密码认证失败")
        # ATYP=3 passes the hostname to the proxy without a local DNS lookup.
        sock.sendall(b"\x05\x01\x00\x03" + sized(ORIGIN) + b"\x00\x50")
        reply = read_exact(sock, 4)
        check(reply[:3] == b"\x05\x00\x00", "SOCKS5 CONNECT 失败")
        size = read_exact(sock, 1)[0] if reply[3] == 3 else {1: 4, 4: 16}.get(reply[3])
        check(size, "SOCKS5 应答地址类型无效")
        read_exact(sock, size + 2)
        sock.sendall(f"GET /test HTTP/1.1\r\nHost: {ORIGIN}\r\nConnection: close\r\n\r\n".encode())
        with http.client.HTTPResponse(sock) as response:
            response.begin()
            check_body(response, want)


def synced(session, expected):
    state = session.api("state")
    for key in ("revision", "engine", "running", "wanted", "autoStart", "since", "mode", "subId",
                "subs", "nodes", "rules", "host", "port", "proxyAuth", "hasProxyPassword"):
        check(state[key] == expected[key], f"会话间配置未同步，字段 {key}")
    return state


def verify(state, engine, name, proxy):
    check(state["running"] and state["wanted"] and state["engine"] == engine,
          f"{engine} 未处于运行状态")
    check(not state["proxyAuth"], "代理认证未关闭")
    nodes = state["nodes"]
    check([(n["name"], n["protocol"]) for n in nodes] == [("A", "http"), ("B", "http")]
          and [n["name"] for n in nodes if n["selected"]] == [name],
          f"节点列表或当前选择与 {name} 不符")
    print(f"检查 {engine} / {name} / 免认证 HTTP、CONNECT、SOCKS5", flush=True)
    http_get(proxy, name)
    http_get(proxy, name, tunnel=True)
    socks_get(proxy, name)


def verify_auth(one, two, state, proxy):
    # Only called on a disposable, newly installed fixture with B selected.
    original, replacement = ("验证: " + secrets.token_urlsafe(16) for _ in range(2))
    one.sensitive.update((original, replacement))

    def probe(password, accepted):
        want = "B" if accepted else None
        http_get(proxy, want, password=password)
        http_get(proxy, want, tunnel=True, password=password)
        socks_get(proxy, want, password=password)

    def protected(current, correct, wrong):
        current = synced(two, current)
        check(current["proxyAuth"] and current["hasProxyPassword"], "代理认证未生效")
        print(f"检查 {current['engine']} / B / HTTP、CONNECT、SOCKS5 认证", flush=True)
        probe(None, False)
        probe(wrong, False)
        probe(correct, True)

    state = one.change(state, "proxy.auth", enabled=True, password=original)
    protected(state, original, replacement)
    state = one.change(state, "engine", engine="concord")
    protected(state, original, replacement)
    state = one.change(state, "proxy.auth", enabled=True, password=replacement)
    protected(state, replacement, original)
    state = one.change(state, "proxy.auth", enabled=False)
    verify(synced(two, state), "concord", "B", proxy)
    check(state["hasProxyPassword"], "停用认证后未保留代理密码")
    state = one.change(state, "proxy.auth", enabled=True)
    protected(state, replacement, original)
    return one.change(state, "proxy.auth", enabled=False)


def run():
    check(len(sys.argv) == 5, "需要面板 URL、混合端口和两个测试节点 URL")
    admin = os.getenv("ADMIN_PASSWORD")
    check(admin, "请设置 ADMIN_PASSWORD")
    address = endpoint(sys.argv[1], panel=True)
    proxy = (address[0], int(sys.argv[2]))
    check(0 < proxy[1] <= 65535, "混合端口无效")
    peers = [endpoint(raw) for raw in sys.argv[3:]]
    check(peers[0] != peers[1], "测试节点地址重复")
    sensitive = {admin, CANARY}
    one, two = Session(address, sensitive), Session(address, sensitive)
    one.api("state", expected=401)
    one.api("password", {}, expected=401)
    one.api("action", {}, expected=401)
    access = one.login(admin, install=os.getenv("MEWBOX_TEST_INSTALL") == "1" and not os.getenv("VERIFY_RESTART"))
    if access["consentRequired"]:
        check(os.getenv("MEWBOX_TEST_INSTALL") == "1",
              "请先在面板完成使用声明。仅全新隔离测试实例可设置 MEWBOX_TEST_INSTALL=1")
        one.api("state", expected=403)
        one.api("consent", {"phrase": "我知道需要自备节点"})
    check(not two.login(admin)["consentRequired"],
          "第二个会话未读到已确认的使用声明")
    check(one.token != two.token, "两个会话使用了相同的凭据")
    one.api("proxy-password", {}, expected=404)
    state = synced(two, one.api("state"))
    check(not state["proxyAuth"], "仅对未启用代理认证的隔离样本运行本测试")
    subs = state["subs"]
    check(not subs or len(subs) == 1 and subs[0]["name"] == PROFILE and not subs[0]["host"],
          "发现非测试订阅，已停止")
    check(state["mode"] == "rule" and len(state["rules"]) == 1
          and state["rules"][0]["type"] == "MATCH" and state["rules"][0]["target"] == "节点选择",
          "需要默认的 MATCH 节点选择规则")
    case = os.getenv("VERIFY_RESTART", "")
    if case == "off":
        check(subs and not state["autoStart"] and not state["running"] and not state["wanted"]
              and not state["retryAt"], "关闭自启后重启服务异常")
    elif case in ("1", "stop", "disable"):
        check(subs and state["autoStart"], "未保留测试订阅或自启开关")
        verify(state, "concord", "B", proxy)
        if case == "stop":
            state = one.change(state, "stop")
            check(state["autoStart"] and not state["running"] and not state["wanted"],
                  "手动停止代理后自启开关异常")
        elif case == "disable":
            since = state["since"]
            state = one.change(state, "autostart", enabled=False)
            check(not state["autoStart"] and state["since"] == since, "关闭自启影响当前代理")
            verify(state, "concord", "B", proxy)
    else:
        check(not case, "不支持的 VERIFY_RESTART 模式")
        if not subs:
            check(not state["autoStart"], "新安装默认开启了自启")
        if state["running"]:
            state = one.change(state, "stop")
        if state["engine"] != "mihomo":
            state = one.change(state, "engine", engine="mihomo")
        yaml = "proxies:\n" + "".join(
            f"  - name: {name}\n    type: http\n    server: '{ip}'\n    port: {port}\n"
            f"    username: fixture\n    password: {CANARY}\n"
            for name, (ip, port) in zip("AB", peers))
        state = one.change(state, "sub.save", id=subs[0]["id"] if subs else 0,
                           name=PROFILE, yaml=yaml)
        check(state["subs"][0]["count"] == 2 and state["subs"][0]["skipped"] == 0,
              "导入测试订阅失败")
        state = one.change(state, "select", name="A")
        state = one.change(state, "start")
        verify(synced(two, state), "mihomo", "A", proxy)
        old = state
        state = two.change(state, "select", name="B")
        one.api("action", {"action": "select", "name": "A", "revision": old["revision"]}, 409)
        check(state["since"] == old["since"], "Mihomo 切线时重启了内核")
        verify(synced(one, state), "mihomo", "B", proxy)
        if os.getenv("MEWBOX_TEST_INSTALL") == "1" and not subs and not state["hasProxyPassword"]:
            state = verify_auth(one, two, state, proxy)
        else:
            state = one.change(state, "engine", engine="concord")
        verify(synced(two, state), "concord", "B", proxy)
        for name in "AB":
            since = state["since"]
            state = two.change(state, "select", name=name)
            check(state["since"] == since, "Concord 切线时重启了内核")
            verify(synced(one, state), "concord", name, proxy)
        since = state["since"]
        state = one.change(state, "autostart", enabled=True)
        check(state["autoStart"] and state["since"] == since, "开启自启影响当前代理")
        verify(state, "concord", "B", proxy)
    one.api("logout", {})
    one.api("state", expected=401)  # Replay the original, now revoked cookie.
    synced(two, state)
    two.api("logout", {})
    print(f"通过。代理运行={state['running']}，开机后自动开启代理={state['autoStart']}。")


if __name__ == "__main__":
    try:
        run()
    except Failure as exc:
        sys.exit(f"失败：{exc}")
    except Exception as exc:
        # A malformed server response could contain a secret. Never echo it.
        sys.exit(f"失败：{type(exc).__name__}，请检查参数、容器和测试节点")
