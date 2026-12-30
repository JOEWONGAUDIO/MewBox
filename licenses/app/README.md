# MewBox 0.1.0 应用依赖与图形素材

本目录收录管理服务、网页和相关素材的第三方许可与署名。各组件保留原有许可。后端与网页的依赖版本分别记录在 [go.mod](../../go.mod) 和 [pnpm-lock.yaml](../../web/pnpm-lock.yaml)。

## 管理服务

| 组件 | 版权归属 | 许可与声明 |
| --- | --- | --- |
| [Go 1.27.5](https://github.com/golang/go/tree/go1.27.5) 运行时、标准库及随附的 `golang.org/x` 组件 | The Go Authors 等 | [BSD-3-Clause](Go.txt)、[专利声明](Go-PATENTS.txt)、[部分源文件中的第三方声明](Go-NOTICES.txt) |
| [go.yaml.in/yaml/v3 v3.0.6](https://pkg.go.dev/go.yaml.in/yaml/v3@v3.0.6) | Kirill Simonov、Canonical Ltd | [按文件区分 MIT 与 Apache-2.0](go-yaml.txt)、[NOTICE](go-yaml-NOTICE.txt)、[Apache-2.0 全文](Apache-2.0.txt) |

## 网页与素材

| 组件 | 版权归属 | 许可 |
| --- | --- | --- |
| [Vue 3.5.48](https://github.com/vuejs/core) 和同版本的 `@vue/runtime-dom`、`@vue/runtime-core`、`@vue/reactivity`、`@vue/shared` | Yuxi (Evan) You | [MIT](vue.txt) |
| [lucide-vue-next 0.562.0](https://github.com/lucide-icons/lucide) 界面图标 | Lucide Contributors、Cole Bemis | [ISC 与 Feather 部分的 MIT](lucide-vue-next.txt) |
| [flag-icons 7.5.0](https://github.com/lipis/flag-icons) 地区图标 | Panayiotis Lipiridis | [MIT](flag-icons.txt) |
| [world-atlas 2.0.2](https://github.com/topojson/world-atlas) 地图数据包 | Michael Bostock | [ISC](world-atlas.txt) |
| [topojson-client 3.1.0](https://github.com/topojson/topojson-client) 地图数据转换 | Michael Bostock | [ISC](topojson-client.txt) |

点阵地球由[构建脚本](../../web/globe.mjs)根据 `world-atlas/land-110m.json` 生成。原始陆地轮廓数据来自 [Natural Earth](https://www.naturalearthdata.com/about/terms-of-use/)，属于公有领域。Made with Natural Earth.

网页通过 [CSS](../../web/src/style.css) 选用设备已有字体，安装包未附带网页字体文件。

## 网页构建

网页构建使用 [Vite 7.3.8](vite.txt)（VoidZero Inc. 与 Vite 贡献者）、[@vitejs/plugin-vue 6.1.2](plugin-vue.txt)（Yuxi (Evan) You 与 Vite 贡献者）和 [vite-plugin-singlefile 2.3.4](vite-plugin-singlefile.txt)（Richard S. Tallent, II）。三个组件均采用 MIT 许可。Vite 的模块预加载兼容代码随网页一起交付。
