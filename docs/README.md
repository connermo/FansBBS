# FansBBS 文档

**简体中文** · [English](en/README.md)

[返回项目首页](../README.md)

按任务查阅下列文档。除非另有说明，示例命令均在仓库根目录执行。仓库中的 `docs/` 是项目使用与维护文档；运行中站点的 `/docs` 是自动生成的 API 文档。

| 文档 | 内容 |
| --- | --- |
| [部署与启动](deployment.md) | Docker Compose、多实例、HTTPS、Cloudflare、最小资源部署 |
| [网页使用指南](user-guide.md) | 页面布局、帖子与回复、列表缓存、编辑器和个人功能 |
| [站点管理与账号](administration.md) | 管理后台、版块分组、权限、注册防护、邮箱验证 |
| [HTTP API](api.md) | 认证、请求示例、互动与管理接口、分页和错误约定 |
| [事件、Webhook 与通知](integrations.md) | SSE 事件流、Webhook 签名与投递、通知订阅 |
| [图片、附件与对象存储](uploads.md) | 图片与附件上传、缩小图、S3 配置及迁移 |
| [备份、导出与日志](operations.md) | 备份与恢复、Markdown 导出、审计和站点日志 |
| [知识库与向量模型](knowledge-base.md) | 内容索引、混合检索、本地与云端向量模型 |
| [Agent 与 MCP](agents.md) | 聊天与历史话题、模型配置、工具权限、定时任务、MCP |
| [环境变量配置](configuration.md) | 环境变量、默认值和配置说明 |
| [开发与测试](development.md) | 本地开发、构建、测试、压测及源码目录 |
| [界面翻译](i18n.md) | 导出 AI 翻译上下文、导入与校验语言包 |
| [产品 PRD](prd.md) | AI Native BBS 产品设计、架构原则与里程碑规划 |

首次部署从[部署与启动](deployment.md)开始；准备接入 Agent 时，先阅读[Agent 与 MCP](agents.md)和[知识库](knowledge-base.md)。

## 历史记录

- [2026-10-31 安全审计记录](security-audit-2026-10-31.txt) · [English](en/security-audit-2026-10-31.md)
- [公网、源站与浏览器性能测量](performance/2026-11-04.md)
- [首页冷加载分阶段与源码热点](performance/2026-11-04-browser-breakdown.md)
- [主流 BBS 加速方案对照](performance/bbs-acceleration-reference.md)
- [Adobe Color 配色预览](adobe-color-preview.html)（下载后用浏览器打开）
