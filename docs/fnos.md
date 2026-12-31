# MewBox v0.1.4 飞牛原生安装指南

[Docker 部署](../README.zh-CN.md#docker-部署) · [实机验收清单](fnos-checklist.md) · [验证记录](validation.md) · [原生登录页](screenshots/fnos-login.png) · [仪表盘](screenshots/dashboard.png)

MewBox 的 FPK 包含管理网页、Go 服务、[Mihomo v1.19.36](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.36)、[Concord v0.1.1+3](https://github.com/concord-net/concord/releases/tag/v0.1.1%2B3) 和[私有运行库](fpk-runtime.md)。应用使用飞牛专用账号运行，无需安装 Docker、启用 TUN 或创建共享目录。手机和电脑需手动设置代理，共用 NAS 上选择的线路。

**保留订阅和密码请直接升级，卸载或重装会清除应用数据。** 升级前请先[备份到应用目录之外](#维护与排障)。MewBox 的应用标识为 `mewbox`。若现有测试包使用相同标识且版本号更高，不建议直接覆盖安装。降级安装尚未验证。其他应用标识的测试版与 Docker 版使用各自的数据目录，详见[迁移与回退](#迁移与回退)。

## 界面语言

管理页首次打开时跟随浏览器的系统语言偏好。可在登录页、首次声明或「系统设置 → 外观与刷新 → 界面语言」中切换，详见[语言设置](guide.md#选择界面语言)。该设置只影响 MewBox 网页面板，飞牛安装与端口配置向导仍使用简体中文。

## 选择安装包

[应用清单](../packaging/fnos/manifest.in)要求 **fnOS 1.2.1200 及以上**，以便在安装向导中设置[两个服务端口](https://developer.fnnas.com/docs/core-concepts/manifest/)。从 NAS 系统信息确认处理器架构，只安装对应的一份 FPK。

| 设备 | 0.1.4 调试包 | 飞牛平台 |
| --- | --- | --- |
| Intel / AMD 64 位，x86_64 | [MewBox-0.1.4-amd64-debug.fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.4/MewBox-0.1.4-amd64-debug.fpk) | x86 |
| ARM64，aarch64 | [MewBox-0.1.4-arm64-debug.fpk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.4/MewBox-0.1.4-arm64-debug.fpk) | arm |

带 `-debug` 的文件是本地调试包，未使用开发者证书签名。系统可能提示应用未经验证。请仅在自己的测试设备上使用来源可信的包，先核对哈希。正式上架需另行签名和审核。参见飞牛[安装测试说明](https://developer.fnnas.com/docs/quick-started/test-application/)和[应用签名说明](https://developer.fnnas.com/docs/quick-started/app-signing/)。

从 GitHub 下载时，请用 `shasum -a 256 文件名` 或 `sha256sum 文件名` 获取校验值，再与 [SHA256SUMS](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.4/SHA256SUMS) 中同名文件的记录比对。自行构建两份 FPK 后，可在项目根目录执行以下命令。

```sh
(cd dist && shasum -a 256 -c SHA256SUMS-fpk)
```

## 首次安装与接入

1. 使用飞牛管理员账号打开「应用中心 → 手动安装」，选择 FPK 和安装位置。核对开发者名称为 `JoeWongAudio`。网页端口默认为 `9090`，代理端口默认为 `7890`。可选 1024 至 65535 范围内两个不同的空闲 TCP 端口。原生应用直接监听 NAS 端口。
2. 在向导中设置独立的管理密码。至少 12 个字符，UTF-8 总长度不超过 128 字节，避免首尾空白和控制字符。应用使用它生成密码验证值。
3. 启动应用，点击管理员桌面的 **MewBox** 图标。也可在局域网打开 `http://NAS地址:9090/`，将地址和端口换成实际值。左上角显示 fnOS。无需另建账号，使用向导中设置的管理密码登录，点击「首次登录帮助」可以查看提示。考虑到系统可能保留向导参数，建议首次登录后在「系统设置 → 管理账户」修改管理密码，再重新登录。
4. 首次登录后阅读[使用声明](screenshots/consent.png)，输入当前界面显示的确认短语，再点「同意并进入」。在「订阅管理」添加可信的公网 HTTPS 订阅，或手动导入 Clash YAML、逐行节点链接或单层 Base64 编码的链接列表。远程订阅可分别设置[更新周期](screenshots/interval.png)，默认 24 小时，范围 1 至 168 个整小时。检查跳过的节点数，在「代理节点」选择线路，再到仪表盘启动代理。新安装时代理默认关闭。应用中心负责启停整个管理服务，仪表盘电源按钮只控制代理内核。
5. 在手机、电脑或应用中选择 HTTP 或 SOCKS5，填写 NAS 局域网 IP 和向导中的代理端口。默认关闭身份验证，用户名和密码留空。若在「系统设置 → [代理认证](screenshots/proxy-auth.png)」打开了认证，请在设备上填写用户名 `nas` 和单独设置的代理密码。HTTP、HTTPS CONNECT 和 SOCKS5 共用同一 TCP 端口。管理面板仍需要登录，上游节点继续使用订阅中的认证信息。
6. 用已设置代理的应用打开 `http://check.mewbox.test/`，应看到「设备已接入 NAS 代理」。核对「系统设置 → 设备接入」中的最近通过时间。SOCKS5 请使用代理端域名解析。此请求在 NAS 内结束，随后还要用新连接访问实际业务网站才能确认外部线路。

修改[代理认证设置](guide.md#代理认证)会中断正在使用的代理连接。关闭认证会保留已设的密码。请妥善保管应用数据和备份。

**关闭代理认证时，所有能连接代理端口的设备都能使用当前线路。** 请用防火墙限制这两个端口的访问来源，仅向可信局域网开放，禁止公网访问。默认管理网页使用 HTTP，桌面图标仅对管理员可见，但知道地址且能连接端口的设备仍可打开登录页。

## 查看出口 IP

[仪表盘](screenshots/proxy-banner.png)在打开和线路变化后自动查询公网出口。代理停止时显示 NAS 直连出口，运行时查询按内核模式和规则转发。第三方服务 ipnet.coffee 会看到此次请求的公网 IP。[自动查询说明](guide.md#自动显示出口-ip)列出了刷新间隔和隐私影响。启用代理只会启动代理服务，不改写飞牛系统路由或 DNS。

## 开机后自动开启代理

在[系统设置](screenshots/settings.png)打开「开机后自动开启代理」。MewBox 每次启动时都会按已保存的配置开启代理，包括应用中心重新启动应用、端口变更导致服务重启等情况。没有订阅时会跳过，并在运行日志中提示。新安装默认关闭，旧配置按上次保存的启停选择初始化。更改开关不会中断当前代理，临时在仪表盘停止代理也不会取消下次自启。

NAS 重启后，飞牛系统需要先启动 MewBox。原生包提供了飞牛[应用框架](https://developer.fnnas.com/docs/core-concepts/framework/)要求的启停和状态查询入口。[应用清单](https://developer.fnnas.com/docs/core-concepts/manifest/)中的 `ctl_stop=true` 控制应用中心的启停按钮和状态显示。官方文档未说明所有版本都会在开机时自动启动第三方应用，本包也没有改写系统启动项。

首次部署请按[实机清单](fnos-checklist.md)检查重启后的应用状态。如果应用未运行，先确认两个端口均空闲，再从应用中心启动。具备相应权限的管理员也可按官方 [appcenter-cli 文档](https://developer.fnnas.com/docs/cli/appcentercli/)执行 `appcenter-cli start mewbox`。这条命令只启动本次应用，不会修改开机策略。

## 迁移与回退

以下并行试用步骤适用于原服务为 Docker 版或应用标识不同的情况。

1. **备份旧实例。** 停止旧应用或容器后，备份其完整数据目录，保留旧安装包或镜像。不要把旧应用的目录链接到 MewBox，也不要让两个实例共用同一份可写数据。
2. **独立试用。** 若需要并行对比，可恢复旧服务，并为 MewBox 选择其他空闲端口，例如 `18080` 和 `17890`。在新面板重新导入可信订阅，核对规则和线路。Docker 的 `/data` 不会被原生版读取。
3. **切换设备。** 先在一台设备上设置新代理端口，按新面板的认证开关设置客户端，验证接入与实际出口后再更新其他设备。如需继续使用原端口，先停止占用它们的实例，再到飞牛应用设置修改 MewBox 端口。
4. **需要回退时**，先停止 MewBox，恢复旧实例及其原有端口和数据。若旧版要求代理认证，再恢复客户端原有的认证设置。

## 维护与排障

- **修改端口**　已有安装仍使用 `8080` 时，可在飞牛的 MewBox 应用设置中将「管理网页端口」改为 `9090`，保留原代理端口。保存后服务会重启，按新地址打开网页即可。只有更改代理端口时，才需要同步更新设备的代理设置。
- **备份**　先停止应用，再备份 `$TRIM_PKGVAR/data`，通常可通过 `/var/apps/mewbox/var/data` 定位。该目录含 `config.json`、`admin.json` 等文件。若有旧版的 `proxy-password.txt`，新版会保留文件并忽略其中的内容。订阅链接、节点凭据、密码验证值和旧密码均需妥善保护。限制备份访问权限，避免上传到公共仓库。
- **同一应用升级**　要保留订阅、规则、线路、密码和代理自启设置，直接升级。升级脚本按升级前状态恢复管理服务。
- **卸载**　卸载 0.1.4 时会永久删除 MewBox 的订阅、节点、凭据、设置、日志、临时文件及旧测试版自动备份。0.1.2 没有此清理脚本，如需完整卸载，请先升级到 0.1.4 再卸载。
- **重装**　0.1.4 使用安装向导中的新密码和空白配置，首次登录需重新确认使用声明。若旧版卸载后残留数据，安装程序会在新凭据就绪后清除旧记录和自动备份。
- **清理范围**　用户另存的备份、NAS 快照和浏览器保存的语言、主题与刷新间隔不受影响。
- **管理页打不开**　访问 `http://NAS地址:网页端口/healthz`，正常应返回 `ok`。检查应用中心的错误提示和 `$TRIM_PKGVAR/service.log`。代理关闭时，管理服务仍可运行。
- **网页正常、代理不可用**　检查是否已选线并启动代理、设备的认证选项是否与面板一致、防火墙是否放行代理端口。若收到 HTTP 407，核对代理用户名、密码和端口。查看「运行日志」中的内核事件。切线后请建立新连接，切换内核会中断已有代理连接。

## 开发者复测

构建使用独立的临时源码副本，生成的 FPK 放在 `dist`。需要项目的 Go、Node.js 和 pnpm 工具链，以及 Python 3.9+、Bash、curl、tar、gzip、SHA-256 工具和官方 [fnpack](https://developer.fnnas.com/docs/cli/fnpack/)。请使用支持 `build --nosign` 的版本。网页测试还需可用的 Chromium。

图标源文件为 [MewBox-1000.png](../brand/MewBox-1000.png)。打包使用 `packaging/fnos/ICON.PNG` 和 `ICON_256.PNG`，尺寸分别为 64 × 64 和 256 × 256。包检查脚本也会核对桌面入口引用的两张 PNG。

```sh
export FNPACK_BIN=/absolute/path/to/fnpack
make fpk
make fpk-ui-test
python3 scripts/check-fpk.py dist/MewBox-0.1.4-amd64-debug.fpk amd64
python3 scripts/check-fpk.py dist/MewBox-0.1.4-arm64-debug.fpk arm64
```

默认使用 `fnpack build --nosign`。正式签名构建需要先通过官方流程在构建机导入开发者证书，再运行 `python3 scripts/build-fpk.py --signed`。不要将私钥放进项目。结构检查只确认签名文件是否存在，无法验证签名信任链或实际安装效果。

在架构匹配的独立 Linux 测试环境中，用普通账号执行下方命令。仅测试可信的本地构建，脚本会在临时目录运行包内程序，短暂监听 38781 至 38784 端口。需要 Bash、flock、GNU tar、coreutils、可执行的临时目录和支持硬链接的本地数据文件系统。

```sh
bash scripts/test-fpk.sh dist/MewBox-0.1.4-amd64-debug.fpk
```

以上命令供复测使用。当前版本的测试范围和实际结果请查阅[验证记录](validation.md)。飞牛应用中心的真实安装、桌面入口、系统重启和升级行为请按[实机验收清单](fnos-checklist.md)另行核对。

脚本与目录参照飞牛[应用框架](https://developer.fnnas.com/docs/core-concepts/framework/)、[应用入口](https://developer.fnnas.com/docs/core-concepts/app-entry/)、[用户向导](https://developer.fnnas.com/docs/core-concepts/wizard/)和[专用账号权限](https://developer.fnnas.com/docs/core-concepts/privilege/)设计。
