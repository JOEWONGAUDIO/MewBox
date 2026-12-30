# MewBox 的 FPK 和 SPK 私有运行库

[飞牛原生安装指南](fnos.md) · [群晖原生安装指南](synology.md) · [构建脚本](../scripts/fpk-runtime.py) · [验证记录](validation.md)

[Concord v0.1.1+3 官方发行页](https://github.com/concord-net/concord/releases/tag/v0.1.1%2B3)同时提供 GNU 和 musl 版本。GNU 版依赖系统 glibc、libstdc++ 和 libgcc。FPK 和 SPK 复用 Docker 构建时选用的同版 musl 文件，并携带它需要的动态加载器和运行库。安装和运行时无需 Docker、Alpine 包管理器或 root 权限来安装库。

## 构建

在仓库根目录执行下面的命令。构建机需要 Python 3.9 或更高版本，首次下载还需要 curl。每个架构独立使用一个暂存目录。

```sh
python3 scripts/fpk-runtime.py amd64 .local/fpk-runtime/test-amd64/app
python3 scripts/fpk-runtime.py arm64 .local/fpk-runtime/test-arm64/app
```

脚本默认读取 `dist/linux-<arch>/concord`。构建流程若已准备好内核，用 `--core-dir <目录>` 指向放有原版 `concord` 的目录。它只读取该文件，不调用内核或安装软件。运行 `make fpk` 或 `make spk` 时，[共享构建脚本](../scripts/native.py)会按架构准备内核并传入临时目录，无需手动执行这两条命令。

首次运行按需从 [Alpine v3.23 main](https://dl-cdn.alpinelinux.org/alpine/v3.23/main/) 下载三个指定版本的 APK，合计每个架构约 1.5 MiB。默认存入 `.local/fpk-runtime/`，也可通过 `--cache` 指定缓存目录。预热缓存后可复制到其他构建机，离线构建示例如下。

```sh
python3 scripts/fpk-runtime.py amd64 .local/fpk-runtime/test-amd64/app \
  --core-dir dist/linux-amd64 --cache .local/fpk-runtime --offline
```

默认缓存文件名由 Alpine 架构名、连字符和原始 APK 文件名组成，例如 `x86_64-musl-1.2.5-r24.apk`。arm64 对应 `aarch64`。上游更新或撤下旧包后，可用已校验的缓存继续离线构建。缺包或 SHA-256 不符时脚本终止。

## 文件和校验

| 应用内路径 | 来源 | 权限 |
| --- | --- | --- |
| `bin/concord` | 启动脚本 | 0755 |
| `bin/concord.real` | [Concord 原始文件及校验值](https://github.com/concord-net/concord/releases/download/v0.1.1%2B3/SHA256SUMS) | 0755 |
| `lib/ld-musl-<cpu>.so.1` | [musl 1.2.5-r24](https://pkgs.alpinelinux.org/package/v3.23/main/x86_64/musl) | 0755 |
| `lib/libgcc_s.so.1` | [libgcc 15.2.0-r2](https://pkgs.alpinelinux.org/package/v3.23/main/x86_64/libgcc) | 0644 |
| `lib/libstdc++.so.6` | [libstdc++ 15.2.0-r2](https://pkgs.alpinelinux.org/package/v3.23/main/x86_64/libstdc%2B%2B) 中的 `libstdc++.so.6.0.34` | 0644 |
| `licenses/concord-runtime/` | 上游许可、源码、构建配方、下载链接及 SHA-256 清单 | 文件 0644 |

Concord 的散列值来自 [checksums.txt](../scripts/checksums.txt)，APK 和每个 ELF 的独立 SHA-256 固定在 `scripts/fpk-runtime.py`。构建程序只读取 APK 中指定的常规文件，不执行包钩子，也不读取 Docker 镜像。升级前应复核版本、上游来源、两种校验值和授权文本，并分别在两种 Linux 架构上实测。

`scripts/fpk-runtime.licenses` 收录 [Concord LICENSE](https://github.com/concord-net/concord/blob/v0.1.1%2B3/LICENSE)、[musl 源码](https://musl.libc.org/releases/musl-1.2.5.tar.gz)中的 COPYRIGHT 及 [GCC 15.2.0](https://github.com/gcc-mirror/gcc/tree/releases/gcc-15.2.0) 中的 COPYING、COPYING.LIB、COPYING3、COPYING3.LIB 和 COPYING.RUNTIME。上游源代码及构建配方链接同时写入包内 `SOURCES.txt`。对外分发时还需结合分发方式核对相应源码的提供安排。

## 启动与验证

让 `CORE_DIR` 指向应用的 `bin` 目录。入口脚本根据自身路径定位运行库，清除继承的 `LD_PRELOAD`、`LD_LIBRARY_PATH`，用 `exec` 调用私有加载器，并通过 `--library-path` 指定本应用的库目录。加载器本身即 musl 的 libc 实现。启动过程保留进程 PID、参数、当前工作目录和退出码，不修改宿主机的动态库搜索配置。安装路径不能含冒号，所在文件系统须允许执行程序。

在匹配的 Linux 架构上，从已解包的 `app` 目录运行以下检查。第二条命令需传入现有的测试配置文件路径。

```sh
./bin/concord --version
./bin/concord -t -c "$TEST_CONFIG"
```

可用 `./lib/ld-musl-*.so.1 --library-path "$PWD/lib" --list "$PWD/bin/concord.real"` 查看库解析结果。不要直接执行 `bin/concord.real`，否则 Linux 会查找原始 ELF 中指定的系统级 musl 路径。
