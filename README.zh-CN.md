<p align="center">
  <img src="web/src/brand.png" alt="MewBox 小猫图标" width="104">
</p>
<h1 align="center">MewBox</h1>
<p align="center"><a href="README.md">English</a> · <strong>简体中文</strong></p>
<p align="center"><strong>在 NAS 上管理代理，让家里的设备共用一条线路。</strong></p>
<p align="center">
  <a href="https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.5">下载 0.1.5</a> ·
  <a href="#飞牛原生安装">飞牛安装</a> ·
  <a href="#群晖-dsm-原生安装">群晖安装</a> ·
  <a href="#docker-部署">Docker 部署</a> ·
  <a href="docs/guide.md">使用指南</a> ·
  <a href="LICENSE">GPL-3.0</a>
</p>

MewBox 是一个运行在 NAS 上的网页代理管理面板，内置 **Concord** 和 **Mihomo**。在浏览器里导入订阅、测试延迟、选择节点，再把手机、电脑或应用的 HTTP / SOCKS5 代理指向 NAS。以后在网页切换线路，已接入设备的新连接就会使用新线路。

**MewBox 只处理主动接入的流量。** 它不会接管 NAS 的系统流量，也不会修改路由或 DNS。你需要自备订阅或节点。

![MewBox 桌面仪表盘，可查看当前节点、代理地址、出口 IP、实时流量与运行内核](docs/screenshots/dashboard.png)

## 0.1.5 更新内容

仪表盘「订阅用量」现在和「订阅管理」显示同一只小猫。成功导入订阅后，NAS 会随订阅保存小猫的姿势和渐变底色。手动或定时更新、改名、重启服务，甚至换一台设备登录，头像都保持不变。

**从 0.1.4 升级时**，请直接覆盖升级，先用原来的浏览器和面板地址登录。如果面板已打开，请刷新页面。MewBox 会沿用第一个成功同步的浏览器中保存的头像，只有缺失或重复的搭配才会重新分配。删除后重新导入会创建一份新订阅。

![订阅管理中的六只小猫，以及每份订阅的用量和到期时间](docs/screenshots/subscriptions.png)

## 在网页里能做什么

- **管理订阅**　通过公网 HTTPS 更新订阅，或手动导入 Clash YAML、节点链接和 Base64 列表。每份订阅可单独设置更新周期，默认为 24 小时，可选 1–168 小时。16 种小猫姿势与 16 种渐变底色可搭配出 256 种订阅头像。
- **测速与切线**　搜索、收藏节点，批量测速，或一键选出本轮延迟最低的可用节点。支持规则、全局和直连模式。
- **查看连接**　检查出口 IP、网络类型、实时流量和连接来源，按需断开旧连接。小猫的表情和卡片颜色会随代理状态变化。
- **管理服务**　设置开机后自动开启代理，选择是否要求设备提供代理密码。点击右上角「退出登录」并确认后，正在运行的代理服务不受影响。
- **选择语言和外观**　两项默认都跟随系统。可在「系统设置」选择浅色或深色，切换简体中文、繁體中文、English、日本語和 한국어。
- **切换内核**　全新安装默认使用 Concord，可随时切换到 Mihomo。升级会保留原来的内核选择。
- **检查更新**　NAS 默认每周向 GitHub 查询一次正式版。在「系统设置 → 关于 MewBox」里可选择每天、每周、每月或永不检查，也可随时手动检查。发现新版本时，可选择前往下载、忽略此版本或稍后提醒。由你决定何时安装。

<details>
<summary>查看更新设置与隐私说明</summary>

关闭面板后，NAS 仍会按计划通过 HTTPS 查询 GitHub。GitHub 能看到本次请求使用的公网 IP。检查时不会发送订阅、凭据或已安装的版本号。同一台 NAS 的检查周期和忽略记录由各设备共用。选择「永不检查」可关闭定时查询。检查更新不会中断代理。

![关于 MewBox 中的当前版本、自动检查更新周期和立即检查按钮](docs/screenshots/settings.png)

</details>

| 手机仪表盘 | 节点选择 | 系统设置 |
| :---: | :---: | :---: |
| ![手机查看出口 IP 和流量](docs/screenshots/egress-mobile.png) | ![手机搜索和选择节点](docs/screenshots/mobile.png) | ![手机设置自启、主题和语言](docs/screenshots/settings-mobile.png) |

<details>
<summary>查看更多截图 · 首次设置、飞牛登录和小猫捂眼</summary>

| Docker 首次创建管理员 | 飞牛安装后登录 |
| :---: | :---: |
| ![Docker 首次创建管理员](docs/screenshots/docker-setup.png) | ![飞牛管理员登录](docs/screenshots/fnos-login.png) |

![显示密码时小猫会捂住眼睛](docs/screenshots/covered.png)

</details>

## 下载 0.1.5

查看 [0.1.5 发布说明](https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.5) 或 [与 0.1.4 的代码差异](https://github.com/JOEWONGAUDIO/MewBox/compare/0.1.4...0.1.5)。

按 NAS 的处理器和部署方式选择一个文件。每个包都内置管理面板和两个代理内核。**飞牛 FPK 是未签名的本地调试包，群晖 SPK 是未签名的测试包。** 安装前请核对 SHA-256。

| NAS 处理器 | Docker 离线镜像 | 飞牛 fnOS | 群晖 DSM |
| --- | --- | --- | --- |
| Intel / AMD 64 位 | [AMD64 .tar](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-amd64.tar) | [AMD64 .fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-amd64-debug.fpk) | [x86_64 .spk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-0001-x86_64.spk) |
| 64 位 ARM | [ARM64 .tar](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-arm64.tar) | [ARM64 .fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-arm64-debug.fpk) | [armv8 .spk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-0001-armv8.spk) |

[全部发布文件](https://github.com/JOEWONGAUDIO/MewBox/releases/tag/0.1.5) · [SHA-256 校验值](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/SHA256SUMS) · [验证记录](docs/validation.md) · [旧版迁移](docs/guide.md#从开发测试包迁移)

**从旧版升级**　先停止服务，将数据备份到应用目录之外。飞牛和群晖原生版请**直接升级**以保留配置和密码，[卸载或重装会删除应用数据](#卸载飞牛或群晖原生版)。Docker 版请沿用原来的 `/data` 挂载目录。旧版导入的 VMess WebSocket 节点若缺少路径或 Host，请更新订阅或重新导入原始内容。

> [!WARNING]
> 只向可信局域网开放管理和代理端口。管理页默认使用 HTTP。**代理认证默认关闭**，能访问代理端口的设备都能使用这条线路。可在「系统设置 → 代理认证」设置独立密码。请妥善保管包含订阅和凭据的数据目录及备份。

### Docker 部署

在 NAS 的 Docker 镜像管理中导入下载的 `.tar`，用导入的镜像创建容器。选用 bridge 网络，配置两个 TCP 端口和一个可写目录即可。容器默认使用 `10001:10001`，请确保它有权限写入目录。无需特权模式。

| NAS 主机 | 容器内 | 用途 |
| --- | --- | --- |
| `9090/tcp` | `9090/tcp` | 浏览器管理页面 |
| `7890/tcp` | `7890/tcp` | HTTP、HTTPS CONNECT 和 SOCKS5 共用 |
| 专用数据目录 | `/data` | 配置、订阅、规则和凭据 |

也可以把 [compose.yaml](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/compose.yaml) 和离线镜像放在同一个目录里，以有权使用 Docker 的普通用户执行以下命令。ARM64 设备请将第一行的 `amd64` 改为 `arm64`。

```sh
ARCH=amd64
docker load -i "MewBox-0.1.5-${ARCH}.tar"
mkdir -p data
IMAGE_TAG="0.1.5-${ARCH}" APP_UID="$(id -u)" APP_GID="$(id -g)" \
  docker compose up -d --no-build --pull never
```

启动后立即打开 `http://NAS地址:9090/` 创建管理员账号和密码。**空数据目录的首位设置者将成为管理员**，请在可信设备上完成这一步。[Docker 详细配置](docs/guide.md#在飞牛-docker-试用)

**卸载 Docker 版**　普通 `docker compose down` 会保留挂载目录中的文件。若要移除本项目的独立 Compose 部署并永久删除 MewBox 数据，请将[卸载脚本](scripts/uninstall-docker.py)放入 `compose.yaml` 同级的 `scripts/` 目录。在运行 Docker 的 Linux 主机上进入项目目录，使用原 `DATA_PATH` 执行 `python3 scripts/uninstall-docker.py --purge`。通过 NAS 图形界面创建的容器，请在移除后单独清理专用数据目录。[完整卸载步骤](docs/guide.md#卸载-docker-版)

### 飞牛原生安装

适用于 **fnOS 1.2.1200 及以上**。本次 FPK 为调试构建，仍待飞牛应用中心和实体 ARM 设备验收。

在「应用中心 → 手动安装」选择对应架构的 FPK，核对开发者 `JoeWongAudio`，设置两个端口和管理密码。启动后点击桌面上的 MewBox，直接使用安装时设置的密码登录。无需安装 Docker。[飞牛安装指南](docs/fnos.md) · [实机验收清单](docs/fnos-checklist.md)

### 群晖 DSM 原生安装

适用于 **DSM 7.0-41890 及以上**，套件版本为 `0.1.5-0001`。无需 Docker。安装前确认管理端口 `9090/TCP` 和代理端口 `7890/TCP` 空闲。此版 SPK 的两个端口固定，如果其他容器已占用，请先调整容器映射。

1. 对照[群晖套件架构表](https://help.synology.com/developer-guide/appendix/platarchs.html)，在上方下载表选择对应的 SPK。Intel 或 AMD 64 位机型选 `x86_64`，64 位 ARM 机型选 `armv8`。不支持 32 位机型。
2. 以管理员身份打开「套件中心 → 手动安装」，上传 `.spk`，核对套件名 **MewBox** 和开发者 `JoeWongAudio`。
3. 首次安装或重装时，在向导中设置独立的 MewBox 管理密码，长度为 12–128 字节，首尾不能有空格。直接升级会保留原密码。
4. 启动套件，访问 `http://NAS地址:9090/`，用管理密码登录。按[设备接入步骤](#让设备接入)导入订阅、选择节点并开启代理。设备连接 NAS 的 `7890` 端口。

升级前请在套件中心停止 MewBox，备份 `/var/packages/MewBox/var/data/`。已在隔离的 Linux 环境验证安装脚本和代理连通性，**DSM 套件中心安装和桌面入口仍待实机验证**。[群晖安装及验收指南](docs/synology.md)

### 卸载飞牛或群晖原生版

**卸载 0.1.3 及以上版本会永久删除 MewBox 的订阅、凭据、设置、日志和旧测试版自动备份。** 如需手动备份，请保存到应用目录之外。要完整卸载 0.1.2，请先直接升级到 0.1.5 再卸载。如果已经卸载了 0.1.2，安装 0.1.5 时会清除遗留的 MewBox 数据，使用空白配置和本次设置的新密码。

## 让设备接入

1. 首次登录时阅读使用声明，输入页面显示的确认短语。在「订阅管理」导入自己的订阅或节点。
2. 到「代理节点」选择线路，回到仪表盘点击电源键。看到「运行中」后，复制卡片里的**代理地址**。
3. 在手机、电脑或应用里选择 HTTP 或 SOCKS5，服务器填写 NAS 的局域网 IP，端口填写主机代理端口，默认 `7890`。如果打开了[代理认证](docs/guide.md#代理认证)，填写用户名 `nas` 和单独设置的代理密码。
4. 在已配置代理的应用中访问 `http://check.mewbox.test/`。看到「设备已接入 NAS 代理」后，再打开平时使用的网站，确认外部线路可用。SOCKS5 请使用代理端域名解析。

**使用范围**　当前仅转发 TCP，不支持 UDP、TUN 或透明网关。导入时会筛选受支持的节点，第三方规则和策略组不会自动导入。[协议与导入限制](docs/guide.md#支持范围) · [设备检查与自动恢复](docs/guide.md#设备检查与自动恢复)

**出口 IP 与隐私**　打开仪表盘会自动请求 [ipnet.coffee](https://ipnet.coffee/api/docs)，该服务会看到本次查询的公网 IP。代理停止时显示 NAS 直连出口，运行时按当前规则查询，结果可能仍是直连地址。住宅、机房等类型为估计值。该查询服务[仅供个人非商业使用](https://ipnet.coffee/api/terms)。[查询与刷新机制](docs/guide.md#自动显示出口-ip)

## 开发与贡献

Docker、飞牛和群晖版共用 Go 服务与 Vue 3 / TypeScript 网页。使用 Go 1.25+、Node.js 24、pnpm 11.25.0 和 Make，在仓库根目录执行下列命令。完整依赖与测试方式见[开发与复测](docs/guide.md#开发与复测)、[飞牛打包](docs/fnos.md#开发者复测)和[群晖打包](docs/synology.md#构建与验证)。

```sh
make ui
make cores
make test
go run ./cmd/mewbox serve
```

本地开发默认访问 `http://127.0.0.1:8080/`。欢迎提交 [Issue](https://github.com/JOEWONGAUDIO/MewBox/issues) 或 Pull Request。请用英文撰写 Git 提交的标题和正文。请提供版本、安装方式、处理器架构和复现步骤，并遮盖截图或日志中的订阅地址、节点凭据、令牌和个人 IP。

## 许可与致谢

© JoeWongAudio。MewBox 自有代码采用 [GNU GPL 第 3 版](LICENSE)（`GPL-3.0-only`）。分发修改版时，请按相同许可提供对应源码。

感谢 [Mihomo](https://github.com/MetaCubeX/mihomo) 和 [Concord](https://github.com/concord-net/concord) 提供代理内核，也感谢 [FlClash](https://github.com/concord-net/FlClash) 带来的交互设计灵感。MewBox 是独立项目。各第三方组件保留各自的版权和许可，详见[内核与运行库声明](THIRD_PARTY_NOTICES.md)和[应用依赖与图形素材](licenses/app/README.md)。
