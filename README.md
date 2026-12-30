<p align="center">
  <img src="web/src/brand.png" alt="MewBox cat logo" width="104">
</p>
<h1 align="center">MewBox</h1>
<p align="center"><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a></p>
<p align="center"><strong>Run a proxy on your NAS. Switch routes for your devices from one dashboard.</strong></p>
<p align="center">
  <a href="https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.0">Download 0.1.0</a> ·
  <a href="#docker">Docker</a> ·
  <a href="#native-fnos-app">fnOS</a> ·
  <a href="#connect-a-device">Connect a device</a> ·
  <a href="LICENSE">GPL-3.0</a>
</p>

MewBox is a self-hosted web dashboard for **Mihomo** and **Concord**. Import your subscription, test latency, and choose a proxy server in your browser. Point your phone, computer, or app at the HTTP or SOCKS5 proxy on your NAS. When you switch servers in MewBox, new connections from those devices follow your selection.

**Only devices and apps you configure use the proxy.** MewBox leaves the NAS routing table and DNS settings unchanged. You supply your own subscription or proxy servers.

![MewBox dashboard showing the selected proxy, LAN address, public IP, active core, and traffic](docs/screenshots/en/dashboard.png)

## Features

- **Manage subscriptions.** Fetch subscriptions from public HTTPS URLs or import Clash YAML, individual proxy links, and Base64 lists. Set each subscription to refresh every 1–168 hours. The default is 24 hours.
- **Choose a route.** Search for servers, save favorites, or test latency in bulk. Auto-select tests the available servers and picks the one with the lowest latency. Switch between Rule, Global, and Direct modes.
- **Monitor connections.** Check your public IP, network type, traffic, and connected devices. Close individual connections when needed. The cat on the dashboard changes expression when the proxy starts or stops.
- **Customize startup and access.** Switch cores, start the proxy automatically with MewBox, and set an optional proxy password. The dashboard follows your system language by default and supports English, Simplified Chinese, Traditional Chinese, Japanese, and Korean.

| Dashboard | Proxies | Settings |
| :---: | :---: | :---: |
| ![Public IP and traffic on a phone](docs/screenshots/en/egress-mobile.png) | ![Search and select a proxy on a phone](docs/screenshots/en/mobile.png) | ![Startup, appearance, and language settings](docs/screenshots/en/settings-mobile.png) |

<details>
<summary>More screenshots · First launch and sign-in</summary>

| Create an admin account on Docker | Sign in on fnOS |
| :---: | :---: |
| ![Docker account setup](docs/screenshots/en/docker-setup.png) | ![Native fnOS sign-in](docs/screenshots/en/fnos-login.png) |

![The cat covers its eyes when you reveal your password](docs/screenshots/en/covered.png)

</details>

## Download 0.1.0

Choose one file for your NAS processor and deployment method. The addresses and servers in the screenshots are examples.

| NAS processor | Docker image | Native fnOS app · unsigned debug build |
| --- | --- | --- |
| Intel or AMD 64-bit (x86_64) | [AMD64 .tar](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.0/MewBox-0.1.0-amd64.tar) | [AMD64 .fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.0/MewBox-0.1.0-amd64-debug.fpk) |
| 64-bit ARM (aarch64) | [ARM64 .tar](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.0/MewBox-0.1.0-arm64.tar) | [ARM64 .fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.0/MewBox-0.1.0-arm64-debug.fpk) |

[All release files](https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.0) · [SHA-256 checksums](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.0/SHA256SUMS)

> [!WARNING]
> Restrict both ports to trusted devices on your LAN. The dashboard uses HTTP by default. **Proxy authentication is off by default**, so anyone who can reach the proxy port can use it. Set a separate password under **Settings → Proxy authentication** if needed. Protect your data directory and backups, which contain subscriptions and credentials.

### Docker

Import the downloaded `.tar` in your NAS Docker manager and create a container from the image. Use bridge networking and map two TCP ports and one writable directory. The container runs as user and group `10001:10001` by default. Grant that user write access to the data directory. Privileged mode is unnecessary.

| NAS host | Container | Purpose |
| --- | --- | --- |
| `9090/tcp` | `9090/tcp` | Web dashboard |
| `7890/tcp` | `7890/tcp` | HTTP, HTTPS CONNECT, and SOCKS5 |
| Dedicated data directory | `/data` | Settings, subscriptions, rules, and credentials |

For Docker Compose, save [compose.yaml](compose.yaml) alongside the downloaded image. Run these commands as a regular user with Docker access. On ARM64, set `ARCH=arm64` on the first line.

```sh
ARCH=amd64
docker load -i "MewBox-0.1.0-${ARCH}.tar"
mkdir -p data
IMAGE_TAG="0.1.0-${ARCH}" APP_UID="$(id -u)" APP_GID="$(id -g)" \
  docker compose up -d --no-build --pull never
```

Open `http://<NAS-IP>:9090/` from a trusted device as soon as the container starts. **The first person to complete setup on an empty data directory becomes the administrator.** Create your admin username and password there.

### Native fnOS app

The FPK requires **fnOS 1.2.1200 or later**. Both packages are unsigned debug builds for local testing. This release still needs validation in the fnOS App Center and on physical ARM devices. Verify the SHA-256 checksum and back up your data before installation.

1. Open **App Center → Manual installation** and choose the FPK for your processor.
2. Check that the developer is `JoeWongAudio`. Set the dashboard port, proxy port, and admin password in the installer.
3. Start MewBox and open it from the fnOS desktop. Sign in with the password you set during installation. The native app runs without Docker.

## Connect a device

1. At first sign-in, read the notice and type the confirmation phrase shown on screen. Open **Subscriptions** and import your subscription or proxy list.
2. Choose a server under **Proxies**. On the **Dashboard**, click the power button. When the status reads **Running**, copy the **Proxy address**.
3. Select HTTP or SOCKS5 in your device or app. Enter the NAS LAN address and the host proxy port, which defaults to `7890`. If you enabled proxy authentication, use the username `nas` and your separate proxy password.
4. Open `http://check.mewbox.test/` through the configured proxy. This checks the connection to your NAS. Then open a website you normally use to verify the upstream connection. For SOCKS5, enable remote DNS resolution.

**Protocol support.** MewBox forwards TCP traffic only. It does not support UDP forwarding, TUN, or transparent gateway mode. Imports keep supported proxies and skip third-party rule sets and policy groups.

**Public IP and privacy.** Opening the dashboard automatically sends a request to [ipnet.coffee](https://ipnet.coffee/api/docs), which sees the public IP used for the lookup. When the proxy is stopped, this is the direct public IP of your NAS. When it is running, the lookup follows the active routing rules and may still go direct. Network classifications such as residential or hosting are estimates. The lookup service is [for personal, noncommercial use](https://ipnet.coffee/api/terms).

## Development and contributions

Docker and fnOS share a Go backend and a Vue 3 / TypeScript frontend. Install Go 1.25+, Node.js 24, pnpm 11.25.0, Make, curl, gzip, and a SHA-256 utility. From the repository root, run the following commands.

```sh
make ui
make cores
make test
go run ./cmd/mewbox serve
```

The development server listens on `http://127.0.0.1:8080/` by default.

[Issues](https://github.com/JOEWONGAUDIO/MewBox/issues) and pull requests are welcome. **Write commit subjects and bodies in English.** For bug reports, include the version, deployment method, CPU architecture, and steps to reproduce the problem. Remove subscription URLs, credentials, tokens, and personal IP addresses from logs and screenshots.

Detailed guides in Simplified Chinese cover [configuration and troubleshooting](docs/guide.md), [fnOS packaging](docs/fnos.md), [test results](docs/validation.md), and [hardware validation](docs/fnos-checklist.md).

## License and credits

© JoeWongAudio. MewBox's own code is licensed under the [GNU General Public License, version 3](LICENSE) (`GPL-3.0-only`). If you distribute a modified version, provide the corresponding source under the same license.

Thanks to [Mihomo](https://github.com/MetaCubeX/mihomo) and [Concord](https://github.com/concord-net/concord) for the proxy cores and to [FlClash](https://github.com/concord-net/FlClash) for interface inspiration. MewBox is an independent project. Third-party components retain their respective copyrights and licenses. See [third-party notices](THIRD_PARTY_NOTICES.md) and [application dependencies and artwork](licenses/app/README.md).
