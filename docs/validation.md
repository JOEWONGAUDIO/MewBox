# MewBox 验证记录

[部署说明](../README.zh-CN.md) · [飞牛原生版](fnos.md) · [群晖原生版](synology.md) · [飞牛实机验收清单](fnos-checklist.md)

## 0.1.5

- 已核对两种架构的 Docker 镜像、飞牛 FPK 和群晖 SPK 的版本、架构、内置网页及 [SHA-256 校验值](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/SHA256SUMS)。群晖套件版本为 `0.1.5-0001`，三个平台的面板版本均为 `v0.1.5`。内核沿用 Concord v0.1.1+3 和 Mihomo v1.19.36。
- `make test`、`make verify`、`make ui-test`、`make fpk-ui-test` 和 `make spk-ui-test` 均通过。三套网页测试覆盖五种语言、8 个页面、登录及服务升级重连后的侧边栏和关于卡片。中英文 README 截图均使用演示数据，已核对左下角的 `MewBox · v0.1.5`。
- 在 0.1.4 浏览器中创建两份订阅后原地升级。原标签页重连后正确显示新版本，刷新后两份订阅均保留原来小猫的姿势和底色。对照仪表盘和订阅管理，验证了切换、改名、替换来源、清空浏览器缓存、重启服务以及另一台禁用本地存储的模拟手机访问。另有自动化测试覆盖定时更新、重复头像修复及多个浏览器先后同步。
- 六个安装包各通过 14 项内核自检。两种架构的 Docker 均通过镜像重新导入、HTTP、CONNECT、SOCKS5、可选代理认证、重启以及从 0.1.4 升级测试。四个原生包均验证了从 0.1.4 升级及重启后保留凭据、订阅和头像，并测试了安装、卸载、重装、修复和双内核的 VMess WebSocket 连接。
- 测试使用隔离的 Linux AMD64 环境及 QEMU 模拟的 ARM64。飞牛 FPK 是未签名的本地调试包，群晖 SPK 是未签名的测试包。本次发布尚未在实体 NAS 上验收。

## 0.1.4 历史记录

- 已核对两个 Docker 镜像、两个飞牛 FPK 和两个群晖 SPK 的版本、架构、内置网页及 [SHA-256 校验值](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.4/SHA256SUMS)。群晖套件显示 `0.1.4-0001`，三个平台的面板均显示 `v0.1.4`。
- `make test` 的 Go 竞态测试和静态检查通过。首次运行 `make verify` 时，macOS 隔离测试在 Concord 切回 Mihomo 时收到一次 HTTP 502，代理恢复至切换前的线路。完整复测及随后三轮自检均通过，未能复现该错误。六个 Linux 安装包各通过 14 项自检。
- 两个 Docker 镜像均通过重新导入、双客户端接入、HTTP、CONNECT、SOCKS5、可选代理认证和重启测试。已验证全新安装默认选择 Concord，从 0.1.3 升级后保留原内核、订阅及自启设置。检查更新的周期可独立修改，重启后仍保留。
- 飞牛和群晖原生包均在隔离 Linux 环境中测试了安装、升级、卸载、重装、两种内核的代理认证和 VMess WebSocket。清理测试覆盖更新设置文件、符号链接和无关文件。Docker 清理测试使用模拟的 Docker 命令和临时目录。
- `make ui-test`、`make fpk-ui-test` 和 `make spk-ui-test` 均通过。测试覆盖五种语言、8 个页面、升级重连后的侧边栏和关于卡片、定时与手动检查更新、忽略版本和稍后提醒。已验证 256 种小猫头像组合，在 32 张订阅卡片上检查搜索、重命名、重排和刷新。两份 README 的截图均使用演示数据。
- 本轮发布测试使用本地 Linux AMD64 环境和 QEMU 模拟的 ARM64。飞牛调试包与群晖测试包均未签名，尚未在实体 NAS 上逐一验收本次发布的六个文件。

## 0.1.3 历史记录

- 已核对 Docker 镜像、飞牛 FPK 和群晖 SPK 的两个架构、应用版本及 [SHA-256 校验值](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.3/SHA256SUMS)。群晖套件显示 `0.1.3-0001`，三个平台的面板均显示 `v0.1.3`。
- `make test` 的 Go 竞态测试和静态检查、`make verify` 的双内核验证均通过。六个安装包在隔离的 Linux 环境中各通过 14 项自检。使用 Mihomo 和 Concord 运行时均能读取非零的进程常驻内存。网页测试另检查了采样缺失时显示「—」。
- 两个 Docker 镜像均重新导入，验证了首次创建账号、双客户端接入、HTTP、CONNECT、SOCKS5、切线、可选代理认证与重启恢复。独立 Compose 清理脚本在临时目录中使用模拟的 Docker 命令进行测试。
- 飞牛与群晖的安装脚本均测试了就地升级保留数据、卸载清理、重装使用新凭据、重复回调和异常路径。测试使用临时数据，检查了运行锁、符号链接和无关文件的保护。
- `make ui-test`、`make fpk-ui-test` 和 `make spk-ui-test` 均通过。测试覆盖五种语言、8 个页面、明暗主题跟随系统、退出确认、关于卡片与侧边栏的版本同步，以及服务升级后的版本刷新。中英文 README 截图使用演示数据。
- 本轮发布测试使用本地 Linux AMD64 环境和 QEMU 模拟的 ARM64。FPK 和 SPK 均未签名，尚未在实体 NAS 上逐一验收本次发布的六个文件。

## 0.1.2 历史记录

- 已核对 Docker、飞牛 FPK 和群晖 SPK 各两个架构的包名、版本、架构与 [SHA-256 校验值](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.2/SHA256SUMS)。群晖套件版本为 `0.1.2-0001`。
- Go 竞态测试与 `go vet` 通过。使用 Mihomo 和 Concord 在本地回环环境测试 VMess WebSocket 的旧字段、混合字段、Host 大小写及新旧字段优先级。测试使用隔离节点，不能代表所有服务商。
- Docker、飞牛和群晖网页均通过浏览器测试，覆盖五种语言、桌面和手机布局。群晖安装脚本另在 Linux AMD64 和模拟 ARM64 环境验证了安装、登录、启停、HTTP 与 SOCKS5 连通性、切线、可选代理认证和升级后恢复。
- 两类原生安装包均未签名。群晖套件中心安装、桌面入口和实体 ARM 设备仍待实机验收。详见[群晖验证步骤](synology.md#构建与验证)。

## 0.1.0 历史记录

新包测试使用 Intel Mac、本地 Linux AMD64 虚拟机、Docker 29.5.2 和 QEMU 用户态 ARM64 模拟。订阅、凭据和代理节点均为临时测试数据。FPK 通过 Linux 下的专用普通账号模拟安装和服务管理，未使用飞牛开发者证书签名。新版尚未在飞牛应用中心、物理 ARM 设备或实际服务商订阅上验收。

**旧版实机记录**　在一台已安装旧版的飞牛 NAS 上，NAS 本机及另一台电脑使用独立代理凭据时可通过 HTTP 和 SOCKS5 访问外部 HTTPS 站点。省略凭据时 HTTP 返回 407，SOCKS5 拒绝连接。这是旧版强制认证时的测试结果。

### 登录页与可选代理认证

- 两种架构的 FPK 均检查打包后 `manifest` 的 `maintainer` 为 `JoeWongAudio`。浏览器测试区分[飞牛版登录](screenshots/fnos-login.png)、[Docker 创建账号](screenshots/docker-setup.png)和[Docker 账号登录](screenshots/docker-login.png)。测试覆盖确认密码不匹配、创建、首次声明、重新登录与改密。服务测试覆盖旧密码文件、并发创建及已有安装保护。

- [登录与设置测试](../web/tests/access.mjs)检查全屏背景、卡片和小猫的相对位置，覆盖 320×568、390×844、844×390 和 1440×900。检查输入时视线变化、显示密码时遮眼、隐藏密码后恢复和减少动态效果。两只前腿在遮眼时保持与卡片边缘相连。飞牛登录页仅需安装向导密码，Docker 首次使用时创建账号并确认密码。可查看[手机登录页](screenshots/login-mobile.png)和[认证设置](screenshots/proxy-auth.png)。
- HTTP、HTTP CONNECT 和 SOCKS5 默认允许设备仅凭地址和端口连接。使用[隔离节点测试](../scripts/test-live.py)验证开启认证后，Mihomo 和 Concord 都能用正确密码转发，拒绝未认证或错误密码的连接。切换内核后修改密码，确认旧密码失效。关闭后恢复免密，重新开启时可沿用新密码。
- [服务测试](../internal/panel/proxy_auth_test.go)覆盖旧凭据文件、配置文件权限、管理密码复用限制、输入校验、认证变更失败时的回滚及重启恢复。管理接口仍需登录，不返回已保存的代理密码。旧凭据接口返回 404。
- 在两个架构的 Docker 容器中开启认证并重启，核对认证状态，验证 HTTP CONNECT 和 SOCKS5 仍需正确密码。完成后恢复免认证。
- 代理开关只影响设备接入。订阅中的上游节点继续按各自配置认证。请仅向可信局域网开放。

### 升级与接入记录

- 此前在隔离的 AMD64 Docker 中先用旧镜像保存测试订阅并启动代理，再用新镜像接入同一数据目录。新容器恢复 Concord 的 B 线路，三种请求无需凭据即可转发。配置、初始管理密码、使用声明记录及旧版 `proxy-password.txt` 的校验值均未变化。
- 两个架构的 FPK 还在 Linux 模拟安装环境中使用了自定义代理端口 `7892`。保留旧密码文件后，从虚拟机外仅用地址和端口发出 HTTP、SOCKS5 请求，接入测试页和隔离 B 线路均返回预期内容。
- [连续请求测试](../scripts/test-soak.py)在两种架构的 Docker 容器中各运行约一分钟，每个实例完成 4 次切线和 2 次内核切换。[AMD64](results/soak-amd64.json) 和 [ARM64 模拟](results/soak-arm64.json) 各成功转发 63 次 HTTP 请求和 63 次 SOCKS5 请求，共 252 次，失败 0 次。

### 多语言界面

- [词条测试](../web/tests/catalog.mjs)验证 684 条消息均有四种译文，变量与原文一致，不含重复键。五种语言均随面板一起打包。
- [浏览器语言测试](../web/tests/languages.mjs)检查简繁匹配、多语言优先级、英文回退、切换时即刻更新、刷新后保持、同源标签页同步以及恢复系统偏好。两种部署均检查五种语言的 8 个页面，每页覆盖 320、390、1024、1280 像素四种宽度。
- [交互测试](../web/tests/smoke.mjs)验证各语言确认短语、输入错误提示、历史日志重新翻译、原始节点与订阅名称保留，切换时不改动配置和规则。接入检测使用 HTTP 中文客户端和 SOCKS5 英文客户端，独立按请求语言响应。

### 本轮面板与订阅回归

- 覆盖[首次确认](screenshots/consent.png)、错误输入、未同意时的管理接口限制和跨会话持久化。旧版升级时已运行的代理继续提供服务。
- 验证[订阅更新周期](screenshots/interval.png)的默认值、范围、保存、旧配置兼容及到期判断。浏览器还检查了长节点名的两行布局和应用内代理接入提示。
- [桌面](screenshots/egress.png)和[手机](screenshots/egress-mobile.png)截图使用演示数据。[自动查询测试](../web/tests/egress.mjs)在导航前拦截面板查询，验证停用时自动显示 IPv6、启动后替换为 IPv4、模式切换时丢弃迟到结果、错误后自动重试和普通流量刷新不重复查询。测试不会把真实出口 IP 发给第三方。
- [服务端测试](../internal/panel/egress_test.go)在本地模拟 HTTPS 服务，覆盖 NAS 直连、代理端口认证、查询取消、错误和超时、切线及多端并发去重。实际使用时，NAS 会在已登录的仪表盘打开时自动查询 ipnet.coffee。

### 安装包与内核

首版的网页侧栏显示 `MewBox · v0.1.0`。已核对两个架构的 FPK 清单、Docker 镜像版本标签、离线包文件名及运行实例返回的网页，产品版本均为 `0.1.0`。两个代理内核保留各自的上游版本号。

| 运行环境 | 双内核自检 | HTTP 与 SOCKS5 切线 | 重启恢复 | 安装脚本 |
| --- | --- | --- | --- | --- |
| Docker AMD64 | [14/14](results/docker-amd64.txt) | 通过 | Concord B | 不适用 |
| Docker ARM64 模拟 | [14/14](results/docker-arm64.txt) | 通过 | Concord B | 不适用 |
| FPK AMD64 | [14/14](results/verify-amd64.txt) | 通过 | Concord B | [通过](results/hooks-amd64.txt) |
| FPK ARM64 模拟 | [14/14](results/verify-arm64.txt) | 通过 | Concord B | [通过](results/hooks-arm64.txt) |

- **Docker**　离线构建使用校验过的本地 Alpine 3.23.8 运行环境，移除原应用目录后从空镜像重新建立运行层。用 [stage.sh](../scripts/stage.sh) 构建对应架构的三个程序，在 [Dockerfile](../Dockerfile) 中选择 `ARTIFACTS=prepared` 和本地运行环境。镜像导出后重新加载，在禁用网络的容器中运行 `verify`。Compose 部署后核对程序哈希、用户 `10001:10001`、两个 TCP 端口和单一 `/data` 挂载，两个容器均通过健康检查。
- **飞牛 FPK**　[包结构检查](../scripts/check-fpk.py)核对版本、架构、入口、账号、向导、权限和内核文件。[安装脚本测试](../scripts/test-fpk.sh)覆盖重复启动、异常端口、端口变更、升级前后运行状态、过期 PID 和卸载。两个架构均通过本轮测试。早期 AMD64 开发包有一次测试提前退出，后续未复现。飞牛实机验收时仍需复查端口变更和升级流程。本轮未验证从更高版本号的内部测试包降级安装。
- **真实转发**　四个实例分别通过[联调脚本](../scripts/test-live.py)导入两个[隔离节点](../scripts/testdata/peer/main.go)。脚本使用 HTTP、HTTP CONNECT 和 SOCKS5 验证 Mihomo 与 Concord 下 A、B 线路的实际返回内容，检查管理登录、两个会话同步、过期修改拒绝、退出登录及重启恢复。自检另覆盖错误配置拒绝、错误出口回滚和中断后恢复。

### 管理网页端口

两个架构的 Docker 镜像默认监听 `9090/TCP`，代理端口保留 `7890/TCP`，容器内的 `8080` 已停止监听。AMD64 使用 Compose 默认映射 `9090:9090` 和 `7890:7890`。为同时运行两个实例，ARM64 模拟环境将主机端口改为 `29090` 和 `27890`。浏览器在两个地址都成功打开登录页并访问会话接口。两版均通过健康检查、双内核切线和重启恢复测试。

两个原生 FPK 的安装向导和配置向导均默认使用管理端口 `9090`、代理端口 `7890`，桌面入口仍引用用户设置的网页端口。在 Linux 测试环境中依次用两份安装包的默认值启动，浏览器成功访问登录页和会话接口。通过配置脚本切换到 `8080` 再切回 `9090` 后，旧端口停止监听，代理端口保持不变。飞牛桌面入口的实际跳转仍需实机确认。

### 开机后自动开启代理

- 在[桌面](screenshots/settings.png)和[手机](screenshots/settings-mobile.png)设置页测试开关。无订阅时可以预设，刷新后保留。关闭开关时正在运行的代理保持可用。
- 四个实例均通过两组交叉测试。自启打开、代理手动停止后，重启服务会自动恢复 Concord 的 B 线路。自启关闭、代理仍在运行时，重启服务后仅管理网页可用，代理没有启动或排队重试。
- 另在隔离的 Linux 虚拟机里重启 Docker 守护进程，两个运行中的 Compose 容器均按 `unless-stopped` 策略自动启动。原生包则通过 `cmd/main stop` 和 `cmd/main start` 模拟飞牛调用。四个实例都在代理停止时打开自启，AMD64 使用 Mihomo，ARM64 模拟环境使用 Concord。服务恢复后，在登录面板前直接通过 HTTP 和 SOCKS5 访问测试目标，均返回所选的 B 线路。**飞牛系统开机时是否会调用原生包启动入口仍需实机验收。**
- [后端测试](../internal/panel/service_test.go)覆盖默认关闭、旧配置兼容、缺少订阅时跳过自启、手动启停和自启设置相互独立。[恢复测试](../internal/panel/recovery_test.go)覆盖保存设置期间内核退出、重试中的开关操作和重试次数限制。

### 名称与图标

- [1000 × 1000 PNG](../brand/MewBox-1000.png) 和 256、64 像素版本均已检查尺寸与透明四角。飞牛包内桌面图标与外层应用图标一致。开发用验证报告也内嵌同款图标。
- 对比四个运行实例返回的网页，确认每种部署方式对应的 AMD64 与 ARM64 内容逐字节一致，均包含一份 256 像素图标。浏览器验证了登录页、侧栏、标签图标和主屏幕图标引用相同的图片。
- [浏览器测试](../web/tests/smoke.mjs)覆盖 8 页、10 种宽度，1280 和 390 像素宽度下执行交互流程。两版均未出现意外页面错误或外部请求。截图可查看 [Docker 登录页](screenshots/docker-login.png)、[飞牛登录页](screenshots/fnos-login.png)、[仪表盘](screenshots/dashboard.png)与[手机节点页](screenshots/mobile.png)。
- [代理状态卡片](../web/src/components/ProxyBanner.vue)使用同一个[白猫 SVG](../web/src/components/ProxyCat.vue)完成双向过渡。测试记录启停过程的中间帧，检查取消停止、重返仪表盘、减少动态效果以及小屏下按钮与猫咪的位置。另可查看[桌面停止状态](screenshots/dashboard-stopped.png)和[手机停止状态](screenshots/mobile-stopped.png)。
- 在两倍像素密度下对比停止、过渡和[运行画面](screenshots/proxy-banner.png)。盒子后沿已收进盒盖下方，两侧不再露出白色斜线。
- Go 六个包通过竞态检测和 `go vet`。Linux AMD64 和 ARM64 均通过交叉环境 `go vet`。本机双内核自检通过 14 项。旧数据卷测试检查管理账户、规则与选线，确认旧文件内容保持不变。

### 本地复测

在项目根目录运行。依赖与打包方法见[开发与复测](guide.md#开发与复测)及[原生版构建](fnos.md#开发者复测)。

```sh
make ui
make cores
TEST_CORE_DIR="$PWD/.local/cores/$(go env GOOS)-$(go env GOARCH)" make test
DATA_DIR="$PWD/.local/verify" make verify
make ui-test
make fpk-ui-test
```

两套安装包都在 `dist/` 时，可执行 `(cd dist && shasum -a 256 -c SHA256SUMS-docker && shasum -a 256 -c SHA256SUMS-fpk)` 核对文件。

在隔离的测试实例中，设置 `ADMIN_PASSWORD`，使用新 Docker 账号时额外设置 `ADMIN_USERNAME`。按 [test-live.py](../scripts/test-live.py) 的说明导入测试节点。首次运行前在面板完成使用声明，专用的全新隔离测试实例也可设置 `MEWBOX_TEST_INSTALL=1` 测试确认流程。用相同参数依次运行以下模式，每次变更后都用第二个会话核对保存状态。

| `VERIFY_RESTART` | 操作 |
| --- | --- |
| 未设置 | 验证双内核免认证转发和管理接口访问控制。指定上述全新测试模式时还验证开启认证、改密和关闭认证。最后开启自启，保留 Concord B |
| `stop` | 手动停止代理，保留自启。随后在外部重启应用或容器 |
| `1` | 验证 Concord B 已恢复且 HTTP、SOCKS5 均可使用 |
| `disable` | 关闭自启，确认代理继续转发。随后在外部再次重启应用或容器 |
| `off` | 确认订阅保留，代理已停止且没有待执行的恢复任务 |
