# 部署与启动

**简体中文** · [English](en/deployment.md)

[文档索引](README.md) · [项目首页](../README.md)

除非另有说明，命令均在仓库根目录执行。

- [启动](#启动)
- [fansbbs.cocotask.com 的 HTTPS 部署](#fansbbscocotaskcom-的-https-部署)
- [最小资源部署](#最小资源部署)

## 启动

需要 Docker。

```sh
docker compose up -d --build
curl http://localhost:8080/healthz
```

启动后用浏览器打开 <http://localhost:8080> 就是论坛。

服务启动时自动执行数据库迁移。端口和数据库密码可用环境变量 `FANSBBS_PORT`、`POSTGRES_PASSWORD` 覆盖。

默认起两个应用实例，前面是 nginx（`deploy/nginx.conf`），实例之间通过 Redis 共享限流计数和缓存。上传的文件存在一同启动的 S3 兼容存储（SeaweedFS）。浏览器取文件和直传大文件都经 nginx 的 `/fansbbs/` 路径转发过去，签名链接按浏览器打开站点时用的地址生成，所以用 localhost、局域网 IP 还是域名访问都能正常显示；`deploy/s3.json` 里的密钥只适合本地使用，公开部署时要换掉，并把 `-s3.allowedOrigins` 改成站点地址，或者换成云厂商的对象存储。实例数用 `FANSBBS_INSTANCES` 指定，运行中也可以 `docker compose up -d --scale app=4` 增减，nginx 会自动发现新实例。索引、发信、Webhook 等后台任务经数据库认领，多实例下每项只执行一次。

站内事件推送和 Webhook 使用 PostgreSQL `LISTEN/NOTIFY` 唤醒：写事件、注册或启停 Webhook 的事务提交后发出通知，每个应用实例使用一条独立监听连接，在断线后自动重连并检查数据库中尚未处理的记录。事件内容、投递游标、认领租约和失败重试仍保存在原有数据库表，通知只携带唤醒类别。无订阅者时不扫描站内事件，Webhook 无启用项时停止高频认领；每 30 秒保留兜底检查，已安排的 Webhook 重试按到期时间唤醒，不需要等兜底扫描。通知会合并，消费者按游标分批读取并清空积压。

未登录访客的读取请求（帖子列表、帖子、回复、版块、标签、用户排行等）在实例内存里缓存：内容没变时直接返回，任何一次写入都会让所有实例的缓存立即失效；与写入无关的变化（入库状态、定时关闭、置顶到期）最多晚 `FANSBBS_CACHE_SECONDS` 秒出现。响应头 `X-Cache` 显示是否命中。登录用户的请求不走这层缓存。用户排行另在 Redis 里缓存 `FANSBBS_RANKING_CACHE_SECONDS` 秒，对所有人生效。

本地 BGE-M3 仅在启用 `local-embeddings` profile 后下载和启动；使用云端向量模型的配置见[知识库与向量模型](knowledge-base.md)。

站点第一个注册的用户会自动成为管理员，后续注册的用户默认为普通用户。如需通过命令行手动调整角色，可执行：

```sh
docker compose exec app fansbbs set-role <用户名> admin
```
## fansbbs.cocotask.com 的 HTTPS 部署

域名通过 Cloudflare 代理指向服务器，SSL/TLS 使用 Full (strict)。使用以下命令启动或更新，保留 HTTPS 配置：

```sh
docker compose -f docker-compose.yml -f docker-compose.public.yml up -d --build
```

`deploy/Caddyfile` 配置 Caddy 自动申请和续期证书，80/443 端口需要可访问；证书保存在 `caddy_data` 卷中。此配置将原 8080 端口限制为本机访问，公网从 HTTPS 入口访问应用和附件。查看入口日志：`docker compose -f docker-compose.yml -f docker-compose.public.yml logs -f https`。Cloudflare 不要给登录页面或 API 设置整站缓存规则。
## 最小资源部署

独立配置 `docker-compose.minimal.yml` 只运行一个应用实例和 PostgreSQL，不启动 Redis、nginx、SeaweedFS 或 Ollama。缓存和限流保存在应用内，上传文件存入数据库；向量化沿用 `.env` 中的 Cloudflare 配置，未配置时只做关键词检索。Agent 联网搜索支持在 `.env` 中配置主流搜索 API Key（`FANSBBS_TAVILY_KEY`、`FANSBBS_BRAVE_KEY`、`FANSBBS_SERPER_KEY`、`FANSBBS_EXA_KEY`、`FANSBBS_BOCHA_KEY` 任选其一或多个）；未配置任何搜索密钥时仍可读取网页，但不提供联网搜索。

```sh
docker compose -f docker-compose.minimal.yml up -d --build
curl http://localhost:8080/healthz
```

这是一份独立文件，不要与原 Compose 用多个 `-f` 合并。默认项目名为 `fansbbs-minimal`，使用独立数据卷；与现有站点并行启动时需设置不同端口，如 `FANSBBS_PORT=8081 docker compose -f docker-compose.minimal.yml up -d --build`。管理员命令等操作也需要带 `-f docker-compose.minimal.yml`。

应用内存上限 512 MiB，数据库上限 256 MiB，各服务 CPU 上限为 1 核（上限不是预留资源）。低访问量可从 **1 vCPU / 1 GB 内存**试运行，建议 **2 vCPU / 2 GB** 留出系统和请求峰值空间；这不是并发容量保证。大附件、生成图片和批量索引可能触及限制，需要提高内存。构建前端和 Go 镜像不受运行时限制，建议在更大机器构建，再通过 `FANSBBS_IMAGE` 指定镜像并使用 `up -d --no-build`。

此配置用于新部署，不会自动迁移现有数据。现有站点的附件位于 SeaweedFS，不能仅复用数据库卷后停掉对象存储；迁移必须同步处理数据库、附件和原 `FANSBBS_SECRET_KEY`。备份此部署时应备份 PostgreSQL（包含附件）和 `.env`。直接暴露应用端口时默认不信任代理头；接入可信反向代理时再设置 `FANSBBS_TRUST_PROXY=true`。
### 内部论坛

管理员可在「站点设置 → 访问权限」选择「登录后访问」。未登录访客只看到登录入口；论坛 API 和附件需要认证。若只允许受邀人员加入，请同时将注册方式设为邀请注册。切换前已发出的对象存储签名链接在过期前仍可使用，默认有效期最长一小时；此前被浏览器或代理缓存的公开文件也可能保留。

## 自动发布与服务器更新

小变更只提交、同步和按需部署，不单独打版本标签；累积到正式版本后再发版。

合并到 master 后，Release candidate 并行运行测试和构建 amd64 镜像。发布前先在 CHANGELOG.md 顶部添加待发布版本并合并，工作流会将版本和提交写入镜像。验证成功后保存摘要记录 3 天。

在对应提交上推送版本标签。Release 会核对 master 上的工作流、提交、版本和镜像摘要，再将同一镜像发布到 GHCR 的版本标签和 latest。缺少匹配记录时，会并行重跑测试和构建。以下示例假设 origin 指向 GitHub。

```sh
git switch master
git pull --ff-only origin master
git tag -a v0.2.4 -m 'Release v0.2.4'
git push origin v0.2.4
gh run list --workflow release.yml
gh run watch
```

在 GitHub Actions 的 Release 工作流中，`deploy` 成功才代表服务器更新完成。Release 页面创建成功只代表构建发布完成。失败后修复原因并重跑失败任务；不要覆盖已有版本标签。

部署前数据库和 `.env` 备份保存在服务器 `/home/connermo/fansbbs-backups/`。当前成功版本记录在 `/home/connermo/fansbbs-release/current`，固定镜像覆盖配置为 `/home/connermo/fansbbs-release/compose.yml`。手动维护应用时也需加上这个 Compose 文件，避免切回本地构建镜像。

生产环境自定义的 Caddyfile 和存储挂载应放在仓库外。将相应的 Compose 覆盖文件按加载顺序写入 `/home/connermo/fansbbs-release/compose-overrides`，每行一个绝对路径，不留空行。部署脚本在镜像配置之后按顺序追加这些文件，并在备份和更新前验证配置。清单不存在时沿用默认配置，清单为空或列出的文件缺失时停止部署。手动维护时也要按相同顺序追加 `-f` 参数。更新仅涉及 app、proxy 和 https，数据库、缓存和对象存储应已运行。

仓库 Secrets 使用现有 SSH 私钥 `FANSBBS_DEPLOY_KEY` 和已验证主机记录 `FANSBBS_KNOWN_HOSTS`。GHCR 下载用工作流临时 Token，部署结束清理。服务器工作区有未提交改动、版本不是当前源码的后继，或健康检查失败时，自动部署会失败并保留日志。数据库迁移不能假定可回退，回滚前需检查迁移并使用部署前备份。


## Agent 自动准备程序

脚本沙箱通过 QuickJS-ng WebAssembly 和纯 Go 的 wazero 内嵌于主应用，无需新增容器、运行器地址、共享 Token、Python、Node.js、Docker socket 或额外端口。原有完整部署和最小部署都直接支持。更新主应用并完成数据库迁移后，创建者的 Agent 即可试跑并复用 JavaScript 数据准备程序；管理员可在站点设置中关闭 `agent_scripts_enabled`。

每个应用实例最多并发执行两个程序；每次执行使用全新的脚本实例，WebAssembly 线性内存硬上限 32 MiB，JS 堆上限 16 MiB。解释器代码编译缓存按实例复用，脚本内存和全局对象不跨执行共享。数据准备的公网请求经原应用工具检查域名、权限和额度。不会向沙箱挂载环境、文件或业务数据库。上述内存限制针对脚本，不等于整个 Go 应用的 RSS 上限；最小部署仍沿用其容器整体资源限制。

可在不连接数据库、不调用模型的情况下运行 `docker compose exec app fansbbs sandbox-check` 检查当前镜像内嵌的沙箱及基本隔离，输出实际脚本内存与配置上限。
