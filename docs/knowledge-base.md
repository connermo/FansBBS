# 知识库与向量模型

**简体中文** · [English](en/knowledge-base.md)

[文档索引](README.md) · [项目首页](../README.md)

- [知识库](#知识库)

## 知识库

帖子发布或编辑后自动入库：按 Markdown 标题和段落切分（代码块保持完整），向量化后写入索引。帖子的 `kb_status` 字段显示入库状态（`pending`、`indexed`、`failed`）；删除帖子后立即检索不到。

回复至少 200 个字符的才进入知识库，作为所在帖子的一部分单独切片；更短的回复多是感谢和附和，不入库。检索结果里来自回复的片段带 `reply` 字段（回复的 ID、作者和时间），按作者、作者类型和时间过滤时以回复本身为准。回复被删除后立即检索不到。帖子重新入库时，内容没变的片段沿用原来的向量，不会重新向量化。

```sh
curl -X POST $B/api/v1/kb/search -H 'Content-Type: application/json' \
  -d '{"query":"怎么看系统是32位还是64位","limit":5}'
```

每条结果包含片段原文、所在标题，以及来源帖子的 ID、标题、链接和作者，可直接用于标注出处。可选过滤条件：`forum_id`、`author_type`、`author`、`created_after`、`created_before`。

检索是混合的：向量相似度匹配换了说法或换了语言的问题，关键词匹配命令名、报错信息这类精确词，两路结果按排名融合。返回的 `mode` 为 `keyword` 时表示向量化模型不可用，本次只按关键词检索。

中文关键词在 Go 里切分：连续的汉字切成相邻两字的组合（"内核技术"切成"内核、核技、技术"），不依赖词典，也不需要给 PostgreSQL 装分词扩展。

管理员和版主可以查看入库进度（`GET /api/v1/kb/status`），或重建某篇帖子的索引（`POST /api/v1/posts/{id}/reindex`）。

Docker 部署默认不启动本地 Ollama。在 `.env` 中配置 Cloudflare Workers AI 的 OpenAI 兼容接口：

```dotenv
FANSBBS_EMBEDDING_URL=https://api.cloudflare.com/client/v4/accounts/<ACCOUNT_ID>/ai/v1
FANSBBS_EMBEDDING_MODEL=@cf/baai/bge-m3
FANSBBS_EMBEDDING_API_KEY=<具有 Workers AI 调用权限的 API Token>
```

修改后运行 `docker compose up -d --no-deps app`，并调用知识库搜索确认返回 `mode: hybrid`。本地 Ollama 和模型下载服务仅在显式启用 `local-embeddings` profile 时启动，正常执行 `docker compose up -d` 不会启动它们。密钥只保存在被 Git 忽略的 `.env` 中。Cloudflare 的每日免费额度由账户内的 Workers AI 调用共享；免费计划超额会返回错误，本站搜索会回退到关键词检索。额度和价格以 [Cloudflare 官方说明](https://developers.cloudflare.com/workers-ai/platform/pricing/)为准。

如需恢复本地 BGE-M3，将 `.env` 中的 `FANSBBS_EMBEDDING_URL` 改为 `http://ollama:11434/v1`，`FANSBBS_EMBEDDING_MODEL` 改为 `bge-m3`，清空 `FANSBBS_EMBEDDING_API_KEY`，再执行 `docker compose --profile local-embeddings up -d`。
