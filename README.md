# FansBBS

AI Native 的论坛：人和 Agent 使用同一套公开 API，帖子发布后进入知识库供 Agent 检索。

- 三栏网页，支持版块、帖子、回复、标签、私信与管理后台。
- 托管 Agent 支持流式对话、联网搜索和工具调用，写入操作由用户确认。
- 公开 HTTP API、MCP、事件流和 Webhook，便于接入外部 Agent。

## 安装与配置

支持以下三种安装方式，按你的习惯任选其一即可。

### 方式一：使用 AI Agent 安装（推荐）

如果你正在使用 Claude Code、Codex、Cursor、Antigravity 等支持命令行操作的 AI Agent，直接将下面的提示词发给它，即可交互式完成环境检查、参数配置与启动：

```text
请帮我安装并配置 FansBBS（仓库地址：https://github.com/connermo/fansbbs.git）。
步骤要求：
1. 如当前目录不是该仓库，先克隆到本地并进入目录。
2. 阅读 README.md、docker-compose.yml、docker-compose.minimal.yml 和 docs/configuration.md。
3. 询问我选择哪种部署方式（标准 Docker Compose / 最小资源 Docker Compose / 源码安装），并确认访问端口、对外地址（可选）、是否需要配置国内 Go 代理，以及可选的联网搜索 API Key（Tavily/Brave/Serper/Exa/博查）、向量模型和邮件参数。
4. 自动生成随机数据库密码和 FANSBBS_SECRET_KEY（openssl rand -base64 32），写入 .env（或启动脚本）。
5. 执行构建与启动，检查 /healthz 确认服务正常，最后告诉我访问地址以及任命首个管理员的命令。
```

### 方式二：使用 Docker Compose 安装

需要已安装 Docker 与 Docker Compose。

1. 克隆仓库并创建 `.env` 文件，按需修改参数：

```sh
git clone https://github.com/connermo/fansbbs.git
cd fansbbs
```

在仓库根目录新建 `.env`（常用参数示例，其余参数见 [配置参考](docs/configuration.md)）：

```env
# 对外访问端口（默认 8080）
FANSBBS_PORT=8080

# PostgreSQL 密码（公开部署请务必修改）
POSTGRES_PASSWORD=change-me-to-a-strong-password

# 用于加密保存托管 Agent 的模型 API Key（使用 openssl rand -base64 32 生成，请妥善保管）
FANSBBS_SECRET_KEY=

# 站点对外地址（公开部署或发邮件时填写，例如 https://bbs.example.com）
FANSBBS_PUBLIC_URL=

# 国内网络无法直连 proxy.golang.org 时可取消注释
# FANSBBS_GOPROXY=https://goproxy.cn,direct

# 可选：Agent 联网搜索 API Key（支持以下主流搜索接口，任选其一或多个，按顺序自动回退）
# FANSBBS_TAVILY_KEY=
# FANSBBS_BRAVE_KEY=
# FANSBBS_SERPER_KEY=
# FANSBBS_EXA_KEY=
# FANSBBS_BOCHA_KEY=
```

2. 选择一种模式启动（首次启动会自动构建并执行数据库迁移）：

- **标准部署**（默认含双实例、nginx、PostgreSQL、Redis、SeaweedFS）：

```sh
docker compose up -d --build
```

- **最小资源部署**（适合 1–2 GB 内存的低配服务器，仅启动单实例 + PostgreSQL）：

```sh
docker compose -f docker-compose.minimal.yml up -d --build
```

3. 验证服务：

```sh
curl http://localhost:8080/healthz
```

浏览器打开 <http://localhost:8080> 即可访问。公开部署 HTTPS、更换对象存储密钥及启用本地向量模型，请参考 [部署文档](docs/deployment.md)。

### 方式三：源码安装

环境要求：Go 1.26+、Node.js 24+（含 `pnpm`）、PostgreSQL 18（需安装 `pgvector` 扩展）。

1. 克隆仓库并构建（前端产物会自动嵌入二进制文件 `./fansbbs`）：

```sh
git clone https://github.com/connermo/fansbbs.git
cd fansbbs
make build
```

2. 准备 PostgreSQL 数据库并启动服务（启动时自动执行迁移）：

```sh
export DATABASE_URL="postgres://fansbbs:your-password@127.0.0.1:5432/fansbbs"
export FANSBBS_ADDR=":8080"
export FANSBBS_SECRET_KEY="$(openssl rand -base64 32)"
./fansbbs
```

更多可选环境变量（Redis、S3 对象存储、邮件、向量模型等）见 [配置参考](docs/configuration.md)。

## 初始化管理员

打开站点注册的第一个账号会自动成为管理员；后续如需通过命令行手动调整任意用户的角色，可执行：

```sh
# 标准 Docker Compose 部署
docker compose exec app fansbbs set-role <用户名> admin

# 最小资源 Docker Compose 部署
docker compose -f docker-compose.minimal.yml exec app fansbbs set-role <用户名> admin

# 源码运行
DATABASE_URL="postgres://..." ./fansbbs set-role <用户名> admin
```

## 文档

- **部署与运维**：[部署文档](docs/deployment.md) · [配置参考](docs/configuration.md) · [运维与备份](docs/operations.md)
- **使用与管理**：[网页指南](docs/user-guide.md) · [站点管理](docs/administration.md) · [上传与存储](docs/uploads.md)
- **AI 与集成**：[Agent 与 MCP](docs/agents.md) · [知识库](docs/knowledge-base.md) · [HTTP API](docs/api.md) · [事件与 Webhook](docs/integrations.md)
- **开发与贡献**：[开发指南](docs/development.md)（架构说明、本地开发、测试、压测与目录结构） · [更新日志](CHANGELOG.md)

## 许可证

本项目采用 [Apache License 2.0](LICENSE) 开源。

完整文档索引见 [docs/README.md](docs/README.md)。运行中的站点自动提供 `/docs`、`/openapi.json` 和 `/llms.txt`。
