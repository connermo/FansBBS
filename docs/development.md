# 开发与测试

**简体中文** · [English](en/development.md)

[文档索引](README.md) · [项目首页](../README.md)

除非另有说明，命令均在仓库根目录执行。

- [技术栈与项目背景](#技术栈与项目背景)
- [开发](#开发)
- [测试](#测试)
- [压测](#压测)
- [目录](#目录)

## 技术栈与项目背景

- 后端使用 Go 1.26，数据库为 PostgreSQL（带 `pgvector` 扩展），前端为 Svelte；构建时前端产物（`web/dist`）通过 `embed.go` 嵌入主二进制。
- 产品设计见 [PRD](prd.md)，M1 到 M10 已完成。
- 常用开发命令速查：`make check`（格式与静态检查）、`make test`（前后端单元测试）、`make e2e`（端到端浏览器走查）。

## 开发

需要 Go 1.26、Node 24（带 pnpm）和一个 PostgreSQL。

```sh
DATABASE_URL=postgres://... go run ./cmd/fansbbs   # API，监听 :8080
cd web && pnpm install && pnpm dev                 # 网页开发服务器，接口请求转发到 :8080
```

要让二进制带上网页，先构建前端再构建 Go：

```sh
(cd web && pnpm install && pnpm build) && go build ./cmd/fansbbs
```

没有构建前端时，服务照常启动，只提供 API。Docker 镜像的构建已包含这两步。

如需播放 DSF、DFF，使用 Docker Buildx 和 `make web`、`make dev-web` 或 `make e2e`。首次构建会按[构建脚本](../web/scripts/build-dsd.sh)中的固定版本和校验和编译 [LibAV.js](https://github.com/Yahweasel/libav.js) 专用模块，产物放在 `web/public/dsd`，不纳入 Git。直接使用 pnpm 前可在仓库根目录执行 `docker buildx build --target dsd --output type=local,dest=web/public/dsd .`。Docker 镜像构建自动包含这些模块。

### 快速调试界面

本机没有 Node 时，可直接使用 Docker：

```sh
make dev-web
```

打开 `http://127.0.0.1:5173`，修改 Svelte/CSS 后由 Vite 自动热更新，API 转发到现有的 `127.0.0.1:8080`。首次启动会安装依赖，后续复用 Docker 卷中的依赖。调试服务器仅监听本机；远程开发可通过 SSH 转发 5173 端口。登录和请求会访问当前后端，写操作仍作用于该后端的数据。

界面调试完成后再统一构建、部署。Docker 构建使用 BuildKit 持久保存 Go 模块与编译缓存；首次需预热，后续前端改动仅重新编译受网页资源变化影响的包。缓存只用于构建，不会增加运行容器的内存占用。

## 测试

```sh
make check      # gofmt 和 go vet
make test       # 前端单元测试 + Go 测试
make e2e        # 浏览器走查
make help       # 列出全部命令
```

测试分三层：

- **Go 测试**（`internal/**/_test.go`）：经 HTTP 调用真实的接口，背后是真实的 PostgreSQL。`make test-go` 会用 Docker 起一个专用的测试库（容器 `fansbbs-test-pg`，端口 55432），用完执行 `make test-db-stop` 删除。这些测试会清空目标数据库的 `public` schema，所以不要把 `TEST_DATABASE_URL` 指向有数据的库；未设置时它们会被跳过。测试使用假的向量化实现，不需要 Ollama。设了 `TEST_REDIS_URL` 时缓存测试也跑一遍 Redis；设了 `TEST_S3_ENDPOINT`、`TEST_S3_ACCESS_KEY`、`TEST_S3_SECRET_KEY` 时跑对象存储测试（例如用 `chrislusf/seaweedfs` 镜像的 `server -s3`）。
- **前端单元测试**（`web/src/**/*.test.js`，Vitest + jsdom）：Markdown 的渲染与清洗、路由、接口客户端、登录状态、帖子列表状态和下拉框组件。
- **浏览器走查**（`e2e/`，Playwright）：在一个临时启动的完整站点上，按访客的操作顺序走一遍全部功能，并检查浏览器控制台没有意外报错。脚本自己构建、起库、起服务、收尾；`KEEP=1 make e2e` 会把站点留着供查看。首次运行前需要安装浏览器：`cd e2e && pnpm install && pnpm exec playwright-core install chromium`。
## 压测

`bench/run.sh` 起一个临时数据库，灌入中等规模的数据（2,000 用户、12 个版块、2 万帖子、10 万回复、12 万个赞），解除限流后用 `bench/loadtest` 压各个读接口，输出每秒请求数和延迟分位：

```sh
./bench/run.sh                     # 单实例
INSTANCES=3 REDIS=1 ./bench/run.sh # 三个实例共用数据库和 Redis
C=128 D=20s ./bench/run.sh         # 并发连接数、每个场景的时长
```

压测程序和服务跑在同一台机器上，结果适合比较改动前后，不代表线上容量。
## 目录

- `cmd/fansbbs`：程序入口和 `set-role`、`verify-email`、`restore`、`move-uploads` 子命令
- `internal/api`：HTTP 接口，每类资源一个文件（`forums.go`、`posts.go`、`comments.go`、`reports.go` 等）；另有 MCP 服务、事件流、Webhook、审计日志、鉴权、限流，以及网页静态文件的输出
- `internal/mail`：SMTP 发信和发送队列
- `internal/cache`：多实例共享的限流计数、内容版本和缓存（Redis 或进程内存）
- `internal/blob`：S3 兼容的对象存储
- `internal/kb`：Markdown 切分、分词、向量化、入库任务、混合检索
- `internal/store`：PostgreSQL 读写，文件划分与 `internal/api` 对应；`migrations/` 下是内嵌的迁移脚本
- `web`：网页源码（`src/`，其中 `lib/` 是状态和接口客户端，`components/` 是界面）；`dist/` 是构建产物，由 `embed.go` 嵌入二进制
- `e2e`：浏览器走查脚本
- `bench`：压测脚本、造数 SQL 和压测程序

## 基础组件和包体积

基础组件保留 Svelte 和原生 HTML，借鉴 Astryx 的主题令牌、状态一致性和无障碍原则，不引入 React、StyleX 或额外组件运行时。

- 原生按钮使用 `.btn` / `.icon-btn`，输入框使用 `.input`；避免只为样式增加组件包装。表单提交按钮之外显式写 `type="button"`。图标按钮必须有可访问名称。
- `Tabs.svelte` 统一页面内切换，使用普通文字和细下划线表示选中状态，支持禁用项、方向键、Home / End 和单一 Tab 焦点。`items` 使用稳定的 `value`、`label`，可附 `count`、`panelId`。同时保留多个面板时传 `panelId`，面板设置对应的 `tabpanel` 关系；路由导航继续使用真实链接。
- `Select.svelte` 统一选择器与命令菜单：普通模式使用 listbox / option，`action` 模式使用 menu / menuitem。支持禁用项、方向键、Escape 和焦点归还。窗口监听器仅在打开时注册，关闭即清理。
- `Field.svelte` 为原生控件关联标签、提示和错误。把 children snippet 提供的 attributes 展开到输入框，保持 `id`、`aria-describedby`、`aria-invalid` 一致。
- `Dialog.svelte` 使用原生 dialog 管理焦点和 Escape，保留减少动画偏好，并在动画被打断时保证关闭完成。
- 间距、控件高度、禁用透明度和浮层阴影统一由 `app.css` 的 CSS 变量管理，颜色继续跟随现有主题。组件直接按文件导入，不使用统一导出所有组件的入口。

`pnpm build` 生成 Vite manifest，`pnpm size` 统计入口静态 JS 依赖及全站 JS 的原始/gzip 大小。也可用 `node scripts/bundle-size.mjs /path/to/build` 比较构建目录，或设置 `MAX_ENTRY_GZIP_BYTES` 在 CI 中限制入口 gzip 体积。每次比较使用全新的目录或 `--emptyOutDir`，避免旧哈希产物被重复计数。

图标按实际静态依赖区分：入口使用的图标及公共工具进入 core，页面专用图标合并到延迟加载的 icons-lazy。这样避免把所有后台/编辑器图标提前载入，也避免拆成几十个零碎请求。富文本编辑器、代码高亮和头像素材继续按需加载。入口静态体积不等于页面实际总流量，路由动态依赖应结合浏览器网络请求检查。

本次基础组件调整的同机生产构建对比（入口及完整静态 imports；gzip level 9；不含按路由请求的动态页面）：

| 指标 | 调整前 | 调整后 |
| --- | ---: | ---: |
| 入口静态 JS 原始大小 | 187,539 B | 145,499 B |
| 入口静态 JS gzip | 63,888 B | 55,167 B |
| 入口静态 JS 分块 | 2 | 2 |
| 全站 JS 原始大小 | 1,895,789 B | 约 1,898,780 B |
| 全站 JS 分块 | 51 | 53 |

入口 gzip 减少约 13.7%；全站 JS 因补齐通用交互与表单组件增加约 3 KB（约 0.16%）。没有增加运行时依赖。该结果用于说明加载边界与组件共用的收益，不代表所有路由的实际网络流量。
