# MewBox 群晖原生套件

[简体中文说明](../README.zh-CN.md) · [English overview](../README.md#synology-dsm) · [代理设置](guide.md)

MewBox 在套件中心显示为 **0.1.5-0001**，网页侧边栏和「系统设置 → 关于 MewBox」显示应用版本 **v0.1.5**。套件包含网页管理服务、Mihomo、Concord 和所需的[私有运行库](fpk-runtime.md)。无需 Docker 或 TUN，不改变 NAS 的路由和 DNS 设置。仅在设备或应用主动设置代理时转发 TCP 流量。

**保留订阅和密码请[直接升级](#备份与升级)，卸载或重新安装会清除应用数据。** 请提前将数据备份到套件目录之外。

## 选包和安装

最低目标系统为 DSM 7.0-41890。请根据机型核对[群晖的套件架构表](https://help.synology.com/developer-guide/appendix/platarchs.html)。两个安装包都未签名，供本地测试，32 位 NAS 不适用。

| 处理器 | 套件架构 | 文件名 |
| --- | --- | --- |
| Intel 或 AMD 64 位 | `x86_64` | [MewBox-0.1.5-0001-x86_64.spk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-0001-x86_64.spk) |
| 64 位 ARM | `armv8` | [MewBox-0.1.5-0001-armv8.spk](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/MewBox-0.1.5-0001-armv8.spk) |

1. 运行 `shasum -a 256 文件名` 或 `sha256sum 文件名`，与 [SHA256SUMS](https://github.com/JOEWONGAUDIO/MewBox/releases/download/0.1.5/SHA256SUMS) 中同名文件的校验值比对。确认 NAS 上的 `9090/TCP` 和 `7890/TCP` 空闲。两项端口在这一版 SPK 中固定，不能和同端口的 Docker 容器同时运行。
2. 以管理员身份进入 DSM「套件中心 → 手动安装」，上传对应架构的 SPK。核对套件名称 MewBox 和开发者 JoeWongAudio。
3. 在安装向导设置独立的管理密码，长度为 12 至 128 字节，首尾不能有空格。若以前装过 MewBox，请先查看[卸载与重装](#卸载与重装)。
4. 启动套件，在套件中心打开 MewBox，或从可信局域网访问 `http://NAS地址:9090/`。管理页使用 HTTP，请勿直接暴露到公网。
5. 用安装时设置的密码登录，阅读并确认使用声明，导入订阅、选线，在仪表盘开启代理。
6. 客户端填写 NAS 局域网 IP 和端口 `7890`，选择 HTTP 或 SOCKS5。代理认证默认关闭，可在「系统设置」单独开启。经代理访问 `http://check.mewbox.test/` 验证接入，再用平时访问的网站检查上游线路。

套件只在启动后按「开机后自动开启代理」设置恢复代理。若管理页可以打开而代理不可用，请核对订阅、仪表盘运行状态、7890 端口和 DSM 防火墙的局域网访问规则。套件不会自动开放防火墙端口。

## 备份与升级

在套件中心停止 MewBox，备份 `/var/packages/MewBox/var/data/` 的完整内容及权限，妥善保护里面的订阅和凭据。使用「手动安装」选择更高版本的同名 SPK，升级后核对订阅、收藏、当前线路和自启状态。不要让 Docker 和群晖套件共用一个可写数据目录。

套件使用专用账号。管理密码只通过安装向导初始化，服务保存校验信息。持久化数据使用 DSM 分配的 `SYNOPKG_PKGVAR/data`，临时内核配置使用 `SYNOPKG_PKGTMP/mewbox`。请参阅[群晖目录规范](https://help.synology.com/developer-guide/integrate_dsm/fhs.html)和[安装及升级脚本顺序](https://help.synology.com/developer-guide/synology_package/scripts.html)。

## 卸载与重装

DSM 在卸载时会保留套件的 `var` 数据目录。根据[套件操作状态](https://help.synology.com/developer-guide/synology_package/script_env_var.html)，升级也会执行卸载与安装脚本。希望保留订阅和密码时，请直接升级。

- **卸载**　卸载 0.1.5-0001 时会永久删除 MewBox 的订阅、节点、凭据、设置、日志、临时文件及旧测试版自动备份。旧版 0.1.2-0001 没有此清理脚本，重装旧版可能沿用原密码和设置。如需完整卸载，请先升级到 0.1.5-0001 再卸载。
- **重装**　新凭据就绪后，安装程序会清除旧版卸载后遗留的 MewBox 数据，不再保留自动备份。首次登录使用新密码，需重新确认使用声明。订阅和节点为空，代理与自启默认关闭。
- **清理范围**　用户另存的备份、NAS 快照和浏览器保存的语言、主题与刷新间隔不受影响。

## 构建与验证

在项目开发环境之外还需要 Python 3.9+ 和 Bash。构建脚本会校验上游内核及运行库，按架构生成安装包。无需开发者证书即可生成本地测试包。

```sh
make spk
make spk-ui-test
(cd dist && shasum -a 256 -c SHA256SUMS-spk)
```

在隔离的 Linux 测试机中，以普通账号对匹配的架构执行下列脚本。需要 Bash、flock、GNU tar、coreutils，以及可执行的临时目录。脚本短暂占用 9090、7890 端口。请只测试可信的本地构建。

```sh
bash scripts/test-spk.sh dist/MewBox-0.1.5-0001-x86_64.spk
```

使用隔离节点检查安装脚本、密码登录、启停、双内核 HTTP 与 SOCKS5、切线、代理认证和升级后恢复。查看[验证记录](validation.md)了解当前版本已通过的测试。

**DSM 实机待验收。** 在套件中心检查包识别、图标、向导、启动状态、桌面入口、重启 NAS 后的行为，以及后续更高构建号的覆盖升级。用独立测试实例和模拟订阅检查升级保留配置、卸载后重装只接受新密码、订阅为空，并确认卸载完成时已清除旧记录及自动备份。实体 ARM 机型仍需另行验证。
