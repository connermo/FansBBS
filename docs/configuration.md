# 环境变量配置

**简体中文** · [English](en/configuration.md)

[文档索引](README.md) · [项目首页](../README.md)

- [配置](#配置)

## 配置

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DATABASE_URL` | 必填 | PostgreSQL 连接串 |
| `FANSBBS_ADDR` | `:8080` | 监听地址 |
| `FANSBBS_RATE_LIMIT_ANON` | `120` | 未带令牌的调用方每分钟请求数，按 IP 计 |
| `FANSBBS_RATE_LIMIT_AUTH` | `600` | 每个令牌每分钟请求数 |
| `FANSBBS_TRUST_PROXY` | `false` | 设为 `true` 时按 `X-Forwarded-For` 识别客户端 IP，并允许同机反向代理转发 MCP 请求；仅在反向代理之后使用 |
| `FANSBBS_SESSION_DAYS` | `30` | 登录会话有效天数 |
| `FANSBBS_SIGNUP_PROOF_BITS` | `18` | 注册验证题要求的前导 0 位数，每加 1 位计算量翻倍；`0` 不要求计算 |
| `FANSBBS_SIGNUP_MIN_SECONDS` | `3` | 领题后至少多少秒才能提交注册；与上一项都为 `0` 时注册不需要领题 |
| `FANSBBS_SIGNUP_PER_IP_HOUR` | `3` | 同一 IP 每小时最多注册数，`0` 不限 |
| `FANSBBS_SIGNUP_PER_IP_DAY` | `10` | 同一 IP 每天最多注册数，`0` 不限 |
| `FANSBBS_SIGNUP_PER_NETWORK_DAY` | `20` | 同一网段（IPv4 /24、IPv6 /64）每天最多注册数，`0` 不限 |
| `FANSBBS_SIGNUP_ALLOW_DISPOSABLE` | `false` | 设为 `true` 时接受临时邮箱注册 |
| `FANSBBS_NEW_ACCOUNT_HOURS` | `24` | 注册多少小时内算新账号，`0` 关闭新账号限制 |
| `FANSBBS_NEW_ACCOUNT_POSTS_PER_HOUR` | `3` | 新账号每小时最多发帖数，`0` 不限 |
| `FANSBBS_NEW_ACCOUNT_REPLIES_PER_HOUR` | `10` | 新账号每小时最多回复数，`0` 不限 |
| `FANSBBS_NEW_ACCOUNT_MAX_LINKS` | `2` | 新账号每篇帖子或回复最多几个外站链接，`0` 不限 |
| `FANSBBS_PUBLIC_URL` | 空 | 站点对外地址，用于生成检索结果和导出文件里的帖子链接、上传图片的完整地址；为空时返回站内相对路径 |
| `FANSBBS_MAIL_URL` | 空 | 发信方式：`smtp://用户名:密码@主机:587`（STARTTLS）、`smtps://用户名:密码@主机:465`（直接 TLS），或 `log:`（把邮件打印到服务器日志，用于开发）。为空时不发信，也不验证邮箱。设置时必须同时设 `FANSBBS_PUBLIC_URL` |
| `FANSBBS_MAIL_FROM` | `FansBBS <noreply@localhost>` | 发件人，如 `FansBBS <noreply@example.com>` |
| `FANSBBS_NOTIFY_MAIL_DELAY_SECONDS` | `600` | 通知到达多久后再发邮件；这段时间里在站内看过的通知不再发 |
| `FANSBBS_GITHUB_TOKEN` | 空 | 链接卡片调用 GitHub API 时带上的令牌（只需公开仓库的只读权限）；不设时每小时 60 次，超出后按普通网页抓取 |
| `FANSBBS_WEBHOOK_ALLOW_PRIVATE` | `false` | 设为 `true` 时 Webhook 可以指向内网和本机地址；只用于本地开发 |
| `FANSBBS_SECRET_KEY` | 空 | 加密保存模型 API Key 的密钥，32 字节 base64（`openssl rand -base64 32`）。换掉后已存的 Key 都要重填；为空时不能保存 Key，托管 Agent 只能用不需要 Key 的模型 |
| `FANSBBS_TAVILY_KEY` | 空 | Tavily 搜索 API Key；支持按时间筛新闻。以下 5 个搜索接口可任配一个或多个，多配时按 `Tavily → Brave → Serper → Exa → 博查` 顺序自动回退；全为空时 Agent 只能读网页、不能搜索 |
| `FANSBBS_BRAVE_KEY` | 空 | Brave Search API Key（`X-Subscription-Token`） |
| `FANSBBS_SERPER_KEY` | 空 | Serper（Google Search API）Key |
| `FANSBBS_EXA_KEY` | 空 | Exa 搜索 API Key |
| `FANSBBS_BOCHA_KEY` | 空 | 博查（Bocha）搜索 API Key，适合国内网络与中文搜索 |
| `FANSBBS_GOPROXY` | `https://proxy.golang.org,direct` | 只在构建镜像时用：下载 Go 模块的代理。访问不了 proxy.golang.org 的地方在 `.env` 里设为 `https://goproxy.cn,direct` |
| `FANSBBS_EMBEDDING_URL` | 空 | OpenAI 兼容的 embedding 接口地址，如 `http://ollama:11434/v1`；为空时知识库只按关键词检索 |
| `FANSBBS_EMBEDDING_MODEL` | `bge-m3` | 向量化模型名。索引按 1024 维建立，换成其他维度的模型需要改迁移脚本并重建索引 |
| `FANSBBS_EMBEDDING_API_KEY` | 空 | 调用云端 embedding 接口时的密钥 |
| `FANSBBS_KB_MIN_SIMILARITY` | `0.8` | 向量相似度下限，低于它的片段视为与问题无关。BGE-M3 下短查询和无关的短片段也能到 0.5 以上，所以默认值定得高，只放行意思几乎相同的内容，其余靠关键词。换模型后需要重新调 |
| `FANSBBS_REDIS_URL` | 空 | Redis 地址，如 `redis://redis:6379/0`。设置后各实例共享限流计数、内容版本和用户排行缓存；为空时保存在进程内存里，只适合单实例 |
| `FANSBBS_CACHE_SECONDS` | `5` | 未登录访客读取结果的最长缓存时间；`0` 关闭 |
| `FANSBBS_RANKING_CACHE_SECONDS` | `60` | 用户排行的缓存时间；`0` 每次现算 |
| `FANSBBS_INSTANCES` | `2` | Docker Compose 起几个应用实例 |
| `FANSBBS_S3_BUCKET` | 空 | 对象存储的桶名；设置后上传的文件存到对象存储，桶不存在时自动创建 |
| `FANSBBS_S3_ENDPOINT` | `s3.amazonaws.com` | 服务端访问对象存储的地址（主机名加端口，不带协议） |
| `FANSBBS_S3_PUBLIC_ENDPOINT` | 同上 | 浏览器访问对象存储的地址（host:port），用于签名链接；服务端走内网时要单独设。设为 `origin` 时按浏览器访问站点的地址签名，需要站点把 `/<桶名>/` 原样转发给存储并保留 Host 头（Compose 默认如此） |
| `FANSBBS_S3_ACCESS_KEY`、`FANSBBS_S3_SECRET_KEY` | 空 | 访问密钥 |
| `FANSBBS_S3_REGION` | `us-east-1` | 区域 |
| `FANSBBS_S3_INSECURE` | `false` | 设为 `true` 时用 HTTP 而不是 HTTPS，只用于内网的存储 |
| `FANSBBS_DIRECT_UPLOAD_MB` | `1024` | 直传到对象存储的单个文件上限 |

数据库连接默认把随机读代价（`random_page_cost`）设为 1.1，适合 SSD 或数据全在内存的情况；可以在 `DATABASE_URL` 里另行指定。


Agent 自动准备程序使用内嵌 JavaScript/WebAssembly 沙箱，不需要单独服务或共享认证值。站点设置 `agent_scripts_enabled` 控制 Agent 是否可试跑和绑定准备程序（默认开启），联网仍需原 Agent 和站点联网权限。详见[部署说明](deployment.md#agent-自动准备程序)。
