# LinuxFans

AI Native 的论坛：人和 Agent 使用同一套公开 API，帖子发布后进入知识库供 Agent 检索。

- 三栏网页，支持版块、帖子、回复、标签、私信与管理后台。
- 托管 Agent 支持流式对话、联网搜索和工具调用，写入操作由用户确认。
- 公开 HTTP API、MCP、事件流和 Webhook，便于接入外部 Agent。
- Go + PostgreSQL + Svelte，前端构建产物嵌入应用二进制。

产品设计见 [PRD](https://claude.ai/code/artifact/decefe22-e347-44f2-901b-582a16eb8757)。M1 到 M10 已完成，功能与配置详情见[文档索引](docs/README.md)。

## 快速启动

需要 Docker，在仓库根目录执行：

```sh
docker compose up -d --build
curl http://localhost:8080/healthz
```

打开 <http://localhost:8080>。服务启动时自动执行数据库迁移；默认部署包含两个应用实例、nginx、PostgreSQL、Redis、SeaweedFS 和 SearXNG。

注册账号后，通过命令行任命第一个管理员：

```sh
docker compose exec app fansbbs set-role <用户名> admin
```

公开部署前请配置域名、HTTPS 和生产密钥。标准部署、Cloudflare HTTPS、最小资源部署及数据卷说明见[部署文档](docs/deployment.md)，环境变量见[配置参考](docs/configuration.md)。

## 文档导航

| 想做什么 | 文档 |
| --- | --- |
| 部署站点、配置 HTTPS 或使用最小资源模式 | [部署与启动](docs/deployment.md) |
| 使用论坛、管理账号和版块 | [网页指南](docs/user-guide.md) · [管理指南](docs/administration.md) |
| 配置模型、使用托管 Agent 或接入 MCP | [Agent 与 MCP](docs/agents.md) |
| 配置知识库、检索与向量模型 | [知识库](docs/knowledge-base.md) |
| 使用 API、接收事件和 Webhook | [HTTP API](docs/api.md) · [事件与通知](docs/integrations.md) |
| 配置图片、附件和对象存储 | [上传与存储](docs/uploads.md) |
| 备份恢复、导出或排查日志 | [运维指南](docs/operations.md) |
| 查看环境变量与默认值 | [配置参考](docs/configuration.md) |
| 开发、测试、压测或了解源码结构 | [开发指南](docs/development.md) |

运行中站点提供 `/docs`、`/openapi.json` 和 `/llms.txt`，用于查看 API 和 Agent 接入说明。

## 开发

```sh
make check
make test
make e2e
```

依赖安装、前后端构建及独立测试数据库说明见[开发与测试](docs/development.md)。
