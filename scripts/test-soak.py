#!/usr/bin/env python3
"""Soak an isolated Docker fixture immediately after scripts/test-live.py.

Export ADMIN_PASSWORD and, for new Docker accounts, ADMIN_USERNAME. For example:
    python3 scripts/test-soak.py http://127.0.0.1:18080 17890 --seconds 120

The other local test mapping is 28080/27890. The panel intentionally hides
peer IPs. Use only the private network and A/B fixtures seeded by test-live.py.
The test never imports or replaces a profile. Its JSON request counts include
the exit checks after switches and the final restoration to Concord B.
"""
from concurrent.futures import ThreadPoolExecutor, wait
import importlib.util
import json
import os
from pathlib import Path
import sys
from threading import Barrier
import time

sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("test_live", Path(__file__).with_name("test-live.py"))
live = importlib.util.module_from_spec(spec)
spec.loader.exec_module(live)
check = live.check


def options(argv):
    check(len(argv) == 2 or (len(argv) == 4 and argv[2] == "--seconds"),
          "需要本机面板地址、混合端口和可选的 --seconds 秒数")
    check(tuple(argv[:2]) in {("http://127.0.0.1:18080", "17890"),
                              ("http://127.0.0.1:28080", "27890")},
          "仅允许隔离测试的本机端口组合")
    address = live.endpoint(argv[0], panel=True)
    seconds = int(argv[3]) if len(argv) == 4 else 120
    check(30 <= seconds < 43200, "测试时长至少 30 秒且须短于会话有效期 12 小时")
    return address, (address[0], int(argv[1])), seconds


def require_fixture(s, engine, name):
    subs = s["subs"]
    check(len(subs) == 1 and subs[0]["name"] == live.PROFILE and not subs[0]["host"]
          and not subs[0]["auto"] and subs[0]["count"] == 2 and subs[0]["skipped"] == 0
          and subs[0]["id"] == s["subId"], "仅允许唯一的 MewBox live test 手动订阅")
    rules = s["rules"]
    check(s["mode"] == "rule" and len(rules) == 1 and rules[0]["type"] == "MATCH"
          and rules[0]["enabled"] and rules[0]["target"] == "节点选择" and not rules[0]["value"],
          "仅允许测试环境的默认 MATCH 规则")
    check(s["wanted"] and s["running"] and s["engine"] == engine and s["since"] > 0
          and [(n["name"], n["protocol"]) for n in s["nodes"]] == [("A", "http"), ("B", "http")]
          and [n["name"] for n in s["nodes"] if n["selected"]] == [name],
          "运行状态或测试节点不符，请先完成 test-live.py")


class Soak:
    def __init__(self, address, proxy, stats):
        self.stats = stats
        self.proxy = proxy
        self.sensitive = {live.CANARY}
        self.one = live.Session(address, self.sensitive)
        self.two = live.Session(address, self.sensitive)
        self.engine, self.name = "concord", "B"
        self.state = self.last_sample = None

    def login(self):
        admin = os.getenv("ADMIN_PASSWORD")
        check(admin, "请设置 ADMIN_PASSWORD")
        self.sensitive.add(admin)
        for session in (self.one, self.two):
            session.login(admin)
        check(self.one.token != self.two.token, "两个会话复用了凭据")
        self.sync()
        check(self.state["count"] == 0, "测试开始前已有其他活动连接")

    def sync(self):
        # Compare with our last acknowledged revision too. Never overwrite
        # a concurrent edit, even when both sessions now agree on it.
        first = self.one.api("state") if self.state is None else live.synced(self.one, self.state)
        s = live.synced(self.two, first)
        require_fixture(s, self.engine, self.name)
        self.state = s
        self.stats["session_checks"] += 1
        stamp = (s["since"], s["sampledAt"])
        if s["stale"]:
            self.stats["stale_checks"] += 1
        elif s["sampledAt"] and stamp != self.last_sample:
            self.last_sample = stamp
            self.stats["samples"] += 1
            for field, metric in (("memory", "memory_bytes"), ("count", "connections")):
                value = s[field]
                check(type(value) is int and value >= 0, "面板采样值无效")
                self.stats[metric]["last"] = value
                self.stats[metric]["peak"] = max(self.stats[metric]["peak"], value)

    def select(self, name):
        since = self.state["since"]
        self.state = self.two.change(self.state, "select", name=name)
        self.name = name
        self.stats["node_switches"] += 1
        check(self.state["since"] == since, "热切线路时内核意外重启")
        self.sync()

    def switch(self, engine):
        since = self.state["since"]
        self.state = self.one.change(self.state, "engine", engine=engine)
        self.engine = engine
        self.stats["engine_switches"] += 1
        check(self.state["since"] != since, "切核后未观察到新进程")
        self.sync()

    def pair(self, pool):
        gate = Barrier(2, timeout=live.TIMEOUT)

        def request(get):
            gate.wait()
            get(self.proxy, self.name)

        tasks = {protocol: pool.submit(request, get)
                 for protocol, get in (("http", live.http_get), ("socks5", live.socks_get))}
        wait(tasks.values())  # Never change a route with in-flight probes.
        failed = []
        for protocol, task in tasks.items():
            self.stats[protocol] += 1
            if task.exception() is None:
                self.stats["success"] += 1
            else:
                self.stats["fail"] += 1
                failed.append(protocol)
        check(not failed, "/".join(failed) + " 请求失败或真实出口不符")

    def restore(self):
        self.sync()
        if self.name != "B":
            self.select("B")
        if self.engine != "concord":
            self.switch("concord")

    def run(self, seconds):
        self.login()
        start = time.monotonic()
        try:
            with ThreadPoolExecutor(max_workers=2) as pool:
                change_at = 15
                while True:
                    elapsed = time.monotonic() - start
                    self.sync()
                    # Include a switch due exactly at the deadline. A short
                    # 60-second run must still probe the second core.
                    if change_at <= min(elapsed, seconds):
                        self.select("A" if self.name == "B" else "B")
                        if change_at % 60 == 0:
                            self.pair(pool)  # Confirm the hot switch on the old core first.
                            self.switch("mihomo" if self.engine == "concord" else "concord")
                        change_at += 15
                    self.pair(pool)
                    if elapsed >= seconds:
                        break
                    # Skip missed ticks during a slow core launch instead of
                    # generating a burst of catch-up requests.
                    now = time.monotonic() - start
                    time.sleep(max(0, min(int(now) + 1, seconds) - now))
                if self.name != "B" or self.engine != "concord":
                    self.restore()
                    self.pair(pool)
                self.sync()
                check(self.stats["samples"] and not self.stats["stale_checks"], "面板采样缺失或过期")
        finally:
            self.stats["duration"] = round(time.monotonic() - start, 3)
            if self.name != "B" or self.engine != "concord":
                self.restore()


def main(argv):
    stats = dict(ok=False, duration=0, success=0, fail=0, http=0, socks5=0,
                 node_switches=0, engine_switches=0, session_checks=0,
                 samples=0, stale_checks=0, memory_bytes=dict(last=0, peak=0),
                 connections=dict(last=0, peak=0))
    test = None
    try:
        address, proxy, seconds = options(argv)
        test = Soak(address, proxy, stats)
        test.run(seconds)
        stats["ok"] = True
        stats["final"] = "concord/B"
    except live.Failure as exc:
        stats["error"] = str(exc)
    except (Exception, KeyboardInterrupt) as exc:
        # An unexpected response or command-line argument may contain secrets.
        stats["error"] = type(exc).__name__
    finally:
        if test:
            for session in (test.one, test.two):
                if session.token:
                    try:
                        session.api("logout", {})
                    except Exception:
                        stats["ok"] = False
                        stats.setdefault("error", "会话注销失败")
    print(json.dumps(stats, ensure_ascii=False, separators=(",", ":")))
    return 0 if stats["ok"] else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
