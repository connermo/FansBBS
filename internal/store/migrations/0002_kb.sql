CREATE EXTENSION IF NOT EXISTS vector;

ALTER TABLE posts ADD COLUMN kb_status text NOT NULL DEFAULT 'pending'
    CHECK (kb_status IN ('pending', 'indexed', 'failed'));

-- One row per post that needs (re)indexing. It is written in the same
-- transaction as the post, so a published post can never miss the index.
-- generation changes on every enqueue; a worker that finishes an older
-- generation must not mark the job done.
CREATE TABLE kb_jobs (
    post_id         bigint PRIMARY KEY REFERENCES posts (id),
    generation      bigint NOT NULL DEFAULT 1,
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    locked_until    timestamptz,
    last_error      text
);
CREATE INDEX kb_jobs_due_idx ON kb_jobs (next_attempt_at);

-- tsv is built by the application (it tokenizes Chinese itself), not by a
-- PostgreSQL text search configuration. embedding is NULL when the server
-- runs without an embedding model. 1024 is the dimension of BGE-M3.
CREATE TABLE kb_chunks (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    post_id   bigint NOT NULL REFERENCES posts (id),
    seq       integer NOT NULL,
    heading   text NOT NULL DEFAULT '',
    content   text NOT NULL,
    tsv       tsvector NOT NULL,
    embedding vector(1024),
    UNIQUE (post_id, seq)
);
CREATE INDEX kb_chunks_tsv_idx ON kb_chunks USING gin (tsv);
CREATE INDEX kb_chunks_embedding_idx ON kb_chunks USING hnsw (embedding vector_cosine_ops);

INSERT INTO kb_jobs (post_id) SELECT id FROM posts WHERE deleted_at IS NULL;
