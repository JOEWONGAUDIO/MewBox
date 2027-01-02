<p align="center">
  <img src="web/src/brand.png" alt="MewBox cat logo" width="104">
</p>
<h1 align="center">MewBox</h1>
<p align="center"><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a></p>
<p align="center"><strong>Run a proxy on your NAS. Switch routes for your devices from one dashboard.</strong></p>
<p align="center">
  <a href="https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.5">Download 0.1.5</a> ·
  <a href="#docker">Docker</a> ·
  <a href="#native-fnos-app">fnOS</a> ·
  <a href="#synology-dsm">Synology DSM</a> ·
  <a href="#connect-a-device">Connect a device</a> ·
  <a href="LICENSE">GPL-3.0</a>
</p>

MewBox is a self-hosted web dashboard for **Concord** and **Mihomo**. Import your subscription, test latency, and choose a proxy server in your browser. Point your phone, computer, or app at the HTTP or SOCKS5 proxy on your NAS. When you switch servers in MewBox, new connections from those devices follow your selection.

**Only devices and apps you configure use the proxy.** MewBox leaves the NAS routing table and DNS settings unchanged. You supply your own subscription or proxy servers.

![MewBox dashboard showing the selected proxy, LAN address, public IP, active core, and traffic](docs/screenshots/en/dashboard.png)

## New in 0.1.5

The cat on the dashboard’s **Data usage** card now matches the active subscription in **Subscriptions**. MewBox saves the pose and gradient background on your NAS when you import a subscription. The same cat follows you across devices, even after a scheduled refresh, a rename, or a restart.

**Upgrading from 0.1.4?** After upgrading in place, sign in first with your usual browser at the same dashboard address. Reload the page if it was already open. MewBox imports the first browser’s saved choices and assigns a new combination only where one is missing or duplicated. Deleting and reimporting a subscription gives it a new identity.

![Six subscription cards with different cat avatars, usage, and expiration dates](docs/screenshots/en/subscriptions.png)

## Features

- **Manage subscriptions.** Fetch subscriptions from public HTTPS URLs or import Clash YAML, individual proxy links, and Base64 lists. Set each subscription to refresh every 1–168 hours. The default is 24 hours. With 16 poses and 16 gradient backgrounds, each subscription gets one of 256 cat avatars.
- **Choose a route.** Search for servers, save favorites, or test latency in bulk. Auto-select tests the available servers and picks the one with the lowest latency. Switch between Rule, Global, and Direct modes.
- **Monitor connections.** Check your public IP, network type, traffic, and connected devices. Close individual connections when needed. The cat on the dashboard changes expression when the proxy starts or stops.
- **Customize startup and access.** Start the proxy automatically with MewBox and set an optional proxy password. Use **Sign out** in the top right to end your dashboard session while the proxy keeps running.
- **Choose a language and theme.** Both follow your system by default. Choose light or dark mode and switch between English, Simplified Chinese, Traditional Chinese, Japanese, and Korean in Settings.
- **Switch cores.** New installations use Concord by default. You can switch to Mihomo at any time. Upgrades preserve your selection.
- **Check for updates.** The NAS checks GitHub weekly by default. In **Settings → About MewBox**, choose Daily, Weekly, Monthly, or Never. You can also check manually, skip a release, or ask for a reminder. You decide when to install it.

<details>
<summary>Update settings and privacy</summary>

The NAS checks GitHub over HTTPS, even when the dashboard is closed. GitHub sees the public IP used for the request. The check sends no subscriptions, credentials, or installed version. The schedule and skipped release are shared across devices. Choosing **Never** turns off scheduled checks. Checking for updates leaves the proxy running.

![About MewBox showing the installed version, update schedule, and Check now button](docs/screenshots/en/settings.png)

</details>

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

## Download 0.1.5

Read the [release notes](https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.5) or compare [changes since 0.1.4](https://github.com/JOEWONGAUDIO/MewBox/compare/0.1.4...0.1.5).

Choose one file for your processor and deployment method. Each package includes the dashboard and both proxy cores. **The fnOS FPKs are unsigned debug builds for local testing. The Synology SPKs are also unsigned test builds.** Verify the SHA-256 checksum before installing.

| NAS processor | Docker image | fnOS app | Synology DSM package |
| --- | --- | --- | --- |
| 64-bit Intel or AMD | [AMD64 .tar](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-amd64.tar) | [AMD64 .fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-amd64-debug.fpk) | [x86_64 .spk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-0001-x86_64.spk) |
| 64-bit ARM | [ARM64 .tar](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-arm64.tar) | [ARM64 .fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-arm64-debug.fpk) | [armv8 .spk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-0001-armv8.spk) |

[All release files](https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.5) · [SHA-256 checksums](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/SHA256SUMS)

**Upgrading?** Stop MewBox and back up your data outside the app directory. On fnOS and DSM, **upgrade in place** to keep your settings and password. [Uninstalling or reinstalling deletes app data](#uninstalling-the-native-apps). For Docker, reuse your existing `/data` mount. If an older VMess WebSocket import is missing its path or Host header, refresh the subscription or reimport the original file or links.

> [!WARNING]
> Restrict both ports to trusted devices on your LAN. The dashboard uses HTTP by default. **Proxy authentication is off by default**, so anyone who can reach the proxy port can use it. Set a separate password under **Settings → Proxy authentication** if needed. Protect your data directory and backups, which contain subscriptions and credentials.

### Docker

Import the downloaded `.tar` in your NAS Docker manager and create a container from the image. Use bridge networking and map two TCP ports and one writable directory. The container runs as user and group `10001:10001` by default. Grant that user write access to the data directory. Privileged mode is unnecessary.

| NAS host | Container | Purpose |
| --- | --- | --- |
| `9090/tcp` | `9090/tcp` | Web dashboard |
| `7890/tcp` | `7890/tcp` | HTTP, HTTPS CONNECT, and SOCKS5 |
| Dedicated data directory | `/data` | Settings, subscriptions, rules, and credentials |

For Docker Compose, save [compose.yaml](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/compose.yaml) alongside the downloaded image. Run these commands as a regular user with Docker access. On ARM64, set `ARCH=arm64` on the first line.

```sh
ARCH=amd64
docker load -i "MewBox-0.1.5-${ARCH}.tar"
mkdir -p data
IMAGE_TAG="0.1.5-${ARCH}" APP_UID="$(id -u)" APP_GID="$(id -g)" \
  docker compose up -d --no-build --pull never
```

Open `http://<NAS-IP>:9090/` from a trusted device as soon as the container starts. **The first person to complete setup on an empty data directory becomes the administrator.** Create your admin username and password there.

**Uninstalling Docker** — Ordinary `docker compose down` keeps bind-mounted files. To permanently remove the standalone Compose deployment and its MewBox data, save the [cleanup script](scripts/uninstall-docker.py) under `scripts/` next to `compose.yaml`. From the project directory on the Linux Docker host, run `python3 scripts/uninstall-docker.py --purge` with the original `DATA_PATH`. For a container created in the NAS interface, remove it and then clear its dedicated host data folder.

### Native fnOS app

The FPK requires **fnOS 1.2.1200 or later**. These debug builds still need validation in the fnOS App Center and on physical ARM devices.

1. Open **App Center → Manual installation** and choose the FPK for your processor.
2. Check that the developer is `JoeWongAudio`. Set the dashboard port, proxy port, and admin password in the installer.
3. Start MewBox and open it from the fnOS desktop. Sign in with the password you set during installation. The native app runs without Docker.

### Synology DSM

The native package requires **DSM 7.0-41890 or later** and appears as version `0.1.5-0001`. It runs without Docker. This release uses fixed TCP ports `9090` for the dashboard and `7890` for the proxy. If a container already uses either port, change its host port mapping first.

1. Check your model in [Synology’s architecture table](https://help.synology.com/developer-guide/appendix/platarchs.html). Download the `x86_64` SPK for 64-bit Intel or AMD models or the `armv8` SPK for 64-bit ARM models. Both require a 64-bit NAS.
2. As a DSM administrator, open **Package Center → Manual Install**, select the `.spk`, and check the package name **MewBox** and developer `JoeWongAudio`.
3. For a fresh installation or reinstall, set a separate MewBox admin password in the wizard. Use 12–128 bytes with no leading or trailing spaces. An in-place upgrade keeps your existing password.
4. Start the package and open `http://<NAS-IP>:9090/`. Sign in with your MewBox password, then [connect a device](#connect-a-device) using the NAS address and port `7890`.

Before upgrading, stop MewBox in Package Center and back up `/var/packages/MewBox/var/data/`. The install scripts and proxy traffic have passed isolated Linux tests. **Installation in Package Center and the desktop shortcut still need testing on a Synology NAS.** [Detailed guide in Simplified Chinese](docs/synology.md)

### Uninstalling the native apps

**Uninstalling version 0.1.3 or later permanently deletes MewBox subscriptions, credentials, settings, logs, and automatic backups from earlier test builds.** Save any manual backups outside the app directory. To remove a 0.1.2 installation completely, upgrade it to 0.1.5 first, then uninstall. If you already removed 0.1.2, installing 0.1.5 clears leftover MewBox records and starts with an empty configuration and the new password.

## Connect a device

1. At first sign-in, read the notice and type the confirmation phrase shown on screen. Open **Subscriptions** and import your subscription or proxy list.
2. Choose a server under **Proxies**. On the **Dashboard**, click the power button. When the status reads **Running**, copy the **Proxy address**.
3. Select HTTP or SOCKS5 in your device or app. Enter the NAS LAN address and the host proxy port, which defaults to `7890`. If you enabled proxy authentication, use the username `nas` and your separate proxy password.
4. Open `http://check.mewbox.test/` through the configured proxy. This checks the connection to your NAS. Then open a website you normally use to verify the upstream connection. For SOCKS5, enable remote DNS resolution.

**Protocol support.** MewBox forwards TCP traffic only. It does not support UDP forwarding, TUN, or transparent gateway mode. Imports keep supported proxies and skip third-party rule sets and policy groups.

**Public IP and privacy.** Opening the dashboard automatically sends a request to [ipnet.coffee](https://ipnet.coffee/api/docs), which sees the public IP used for the lookup. When the proxy is stopped, this is the direct public IP of your NAS. When it is running, the lookup follows the active routing rules and may still go direct. Network classifications such as residential or hosting are estimates. The lookup service is [for personal, noncommercial use](https://ipnet.coffee/api/terms).

## Development and contributions

Docker, fnOS, and Synology DSM share a Go backend and a Vue 3 / TypeScript frontend. Install Go 1.25+, Node.js 24, pnpm 11.25.0, Make, curl, gzip, and a SHA-256 utility. From the repository root, run the following commands.

```sh
make ui
make cores
make test
go run ./cmd/mewbox serve
```

The development server listens on `http://127.0.0.1:8080/` by default. To build both DSM packages, install Python 3.9+ and Bash, then run `make spk`. Run `make spk-ui-test` to test the DSM dashboard.

[Issues](https://github.com/JOEWONGAUDIO/MewBox/issues) and pull requests are welcome. **Write commit subjects and bodies in English.** For bug reports, include the version, deployment method, CPU architecture, and steps to reproduce the problem. Remove subscription URLs, credentials, tokens, and personal IP addresses from logs and screenshots.

Detailed guides in Simplified Chinese cover [configuration and troubleshooting](docs/guide.md), [fnOS packaging](docs/fnos.md), [test results](docs/validation.md), and [hardware validation](docs/fnos-checklist.md).

## License and credits

© JoeWongAudio. MewBox's own code is licensed under the [GNU General Public License, version 3](LICENSE) (`GPL-3.0-only`). If you distribute a modified version, provide the corresponding source under the same license.

Thanks to [Mihomo](https://github.com/MetaCubeX/mihomo) and [Concord](https://github.com/concord-net/concord) for the proxy cores and to [FlClash](https://github.com/concord-net/FlClash) for interface inspiration. MewBox is an independent project. Third-party components retain their respective copyrights and licenses. See [third-party notices](THIRD_PARTY_NOTICES.md) and [application dependencies and artwork](licenses/app/README.md).
