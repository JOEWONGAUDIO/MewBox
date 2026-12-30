# MewBox 第三方组件声明

MewBox 的 Docker 镜像、飞牛 FPK 和群晖 SPK 都随附两个独立的代理程序，支持 Linux AMD64 和 ARM64。两个程序均使用上游发布的可执行文件，保留原作者和贡献者的版权及许可。MewBox 与两上游项目相互独立。

## 代理内核与源码

| 项目和贡献者 | 发行版本 | 源码提交 | 上游许可证 |
| --- | --- | --- | --- |
| [MetaCubeX / mihomo](https://github.com/MetaCubeX/mihomo) | [v1.19.36](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.36) | [d3dadabf36a8](https://github.com/MetaCubeX/mihomo/tree/d3dadabf36a8bc9b957f3b023e2b41d47cc17cd0) | [GNU GPL v3](https://github.com/MetaCubeX/mihomo/blob/d3dadabf36a8bc9b957f3b023e2b41d47cc17cd0/LICENSE) |
| [concord-net / Concord](https://github.com/concord-net/concord) | [v0.1.1+3](https://github.com/concord-net/concord/releases/tag/v0.1.1%2B3) | [fcd534e14290](https://github.com/concord-net/concord/tree/fcd534e14290150415c52bff02509ad330499105) | [GNU GPL v3 或后续版本](https://github.com/concord-net/concord/blob/fcd534e14290150415c52bff02509ad330499105/README.md#license) |

可以下载下列上游源码归档。每个归档都适用于两个架构，包含对应版本的构建脚本和依赖清单。自行编译时可能还需下载工具链及依赖。

- [mihomo-v1.19.36-source.tar.gz](https://github.com/MetaCubeX/mihomo/archive/refs/tags/v1.19.36.tar.gz) 包含 `Makefile`、`go.mod`、`go.sum` 和 `.github/workflows/build.yml`。
- [concord-v0.1.1.3-source.tar.gz](https://github.com/concord-net/concord/archive/fcd534e14290150415c52bff02509ad330499105.tar.gz) 包含 `Cargo.toml`、`Cargo.lock`、`vendor/` 和 `.github/workflows/release.yaml`。文件名中的 `0.1.1.3` 对应上游标签 `v0.1.1+3`。

MewBox 的[内核下载脚本](scripts/fetch-cores.sh)列出每个架构选用的上游文件，[校验清单](scripts/checksums.txt)记录原始下载文件的 SHA-256。Mihomo 在校验后解压，Concord 直接使用原始文件。飞牛和群晖版通过启动脚本调用 `bin/concord.real`。

## 许可与致谢

- 两个内核随附相同的 [GNU GPL v3 全文](licenses/GPL-3.0.txt)。其中第 15、16 条说明担保和责任限制。
- Mihomo 的[致谢及命名声明](https://github.com/MetaCubeX/mihomo/blob/d3dadabf36a8bc9b957f3b023e2b41d47cc17cd0/README.md#credits)列出参考项目，并要求与 MetaCubeX 无关联的下游项目在项目名称中避免使用 `mihomo`。
- Concord 的[第三方声明原文](licenses/Concord-NOTICES.txt)列出所用代码、数据和设计的来源及相应许可，文件取自[该版本的上游仓库](https://github.com/concord-net/concord/blob/fcd534e14290150415c52bff02509ad330499105/THIRD_PARTY_NOTICES.md)。
- 飞牛和群晖版另附 musl 和 GCC 运行库。相关版本、源码与许可见[运行库说明](docs/fpk-runtime.md)、[许可文本](scripts/fpk-runtime.licenses)及安装包内的 `licenses/concord-runtime/`。

## 管理服务与网页

[应用依赖与图形素材](licenses/app/README.md)列出 MewBox 管理服务、网页、图标及地图数据的版权归属和许可。MewBox 自有代码采用 [GPL-3.0-only](LICENSE)。
