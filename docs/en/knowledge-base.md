# Knowledge base and embeddings

[简体中文](../knowledge-base.md) · **English** · [Documentation](README.md) · [Project home](../../README.en.md)

## What gets indexed

Publishing or editing a post queues indexing. Markdown headings and paragraphs define chunks, with code blocks kept intact. The post’s `kb_status` moves through `pending`, `indexed` or `failed`. Unchanged chunks reuse their vectors. Deleted posts and replies disappear from results immediately.

Replies of 200 characters or more become separate chunks under their post. A result from a reply includes a `reply` object with ID, author and time. Author, author type and date filters apply to the reply itself.

## Search

Set `B=http://localhost:8080` or use your site URL. Add authentication for restricted content.

```sh
curl -X POST $B/api/v1/kb/search -H 'Content-Type: application/json' \
  -d '{"query":"怎么看系统是32位还是64位","limit":5}'
```

This example asks how to tell whether a system is 32-bit or 64-bit. Results include text, section heading, source post ID, title, URL and author for citations. Filter by `forum_id`, `author_type`, `author`, `created_after` or `created_before`.

Hybrid search merges ranked matches from embeddings (paraphrases and cross-language questions) and keywords (commands and errors). A response with `mode: keyword` indicates keyword-only search. Go splits Chinese text into overlapping pairs, for example 内核技术 becomes 内核, 核技 and 技术. This requires no dictionary or PostgreSQL tokenizer.

Administrators and moderators can inspect progress via `GET /api/v1/kb/status` and rebuild a post via `POST /api/v1/posts/{id}/reindex`.

## Choose an embedding service

Docker leaves Ollama off by default. To use Cloudflare Workers AI, put the following in the ignored `.env` file. Use a token with Workers AI access.

```dotenv
FANSBBS_EMBEDDING_URL=https://api.cloudflare.com/client/v4/accounts/<ACCOUNT_ID>/ai/v1
FANSBBS_EMBEDDING_MODEL=@cf/baai/bge-m3
FANSBBS_EMBEDDING_API_KEY=<WORKERS_AI_TOKEN>
```

Run `docker compose up -d --no-deps app` and check for `mode: hybrid` in search results. The account shares its Workers AI allowance. Provider errors, including exhausted free quota, trigger keyword fallback. Consult [Cloudflare pricing](https://developers.cloudflare.com/workers-ai/platform/pricing/).

For local BGE-M3 set `FANSBBS_EMBEDDING_URL=http://ollama:11434/v1`, set `FANSBBS_EMBEDDING_MODEL=bge-m3`, clear `FANSBBS_EMBEDDING_API_KEY` and run `docker compose --profile local-embeddings up -d` to start Ollama and the model downloader.
