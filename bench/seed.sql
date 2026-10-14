-- A site of middling size for load tests: 2,000 users, 12 forums (four of
-- them sub-forums), 20,000 posts over the last year, 100,000 replies, and
-- likes on both. Run after the server has created the schema.
\set ON_ERROR_STOP on

INSERT INTO users (username, email, password_hash, display_name, email_verified_at, created_at)
SELECT 'user' || i, 'user' || i || '@example.com', 'x', '用户 ' || i, now(), now() - interval '400 days'
FROM generate_series(1, 2000) i;

INSERT INTO forums (slug, name, description, position)
SELECT 'forum' || i, '版块 ' || i, '压测用的版块', i FROM generate_series(1, 8) i;
INSERT INTO forums (slug, name, position, parent_id)
SELECT 'sub' || i, '子版块 ' || i, i, (SELECT id FROM forums WHERE slug = 'forum' || i) FROM generate_series(1, 4) i;

INSERT INTO posts (forum_id, author_id, title, body_md, kb_status, created_at, updated_at, last_activity_at)
SELECT f.id, u.id, '压测帖子 ' || i,
       repeat('这是一段用来压测的正文，包含一些 `代码` 和 **强调**。' || chr(10) || chr(10), 6),
       'indexed', t, t, t
FROM generate_series(1, 20000) i
CROSS JOIN LATERAL (SELECT now() - (i * interval '26 minutes') AS t) ts
JOIN LATERAL (SELECT id FROM forums ORDER BY id OFFSET (i % 12) LIMIT 1) f ON true
JOIN LATERAL (SELECT id FROM users ORDER BY id OFFSET (i * 7 % 2000) LIMIT 1) u ON true;

INSERT INTO comments (post_id, author_id, body_md, created_at, updated_at)
SELECT p.id, u.id, '回复内容 ' || i, p.created_at + interval '1 hour', p.created_at + interval '1 hour'
FROM generate_series(1, 100000) i
JOIN posts p ON p.id = (SELECT min(id) FROM posts) + (i * 13 % 20000)
JOIN users u ON u.id = (SELECT min(id) FROM users) + (i * 31 % 2000);

INSERT INTO post_likes (post_id, user_id, created_at)
SELECT DISTINCT ON (p, u) p, u, now() - (random() * interval '300 days')
FROM (SELECT (SELECT min(id) FROM posts) + (i * 17 % 20000) AS p,
             (SELECT min(id) FROM users) + (i * 29 % 2000) AS u
      FROM generate_series(1, 60000) i) l
ON CONFLICT DO NOTHING;

INSERT INTO comment_likes (comment_id, user_id, created_at)
SELECT DISTINCT ON (c, u) c, u, now() - (random() * interval '300 days')
FROM (SELECT (SELECT min(id) FROM comments) + (i * 19 % 100000) AS c,
             (SELECT min(id) FROM users) + (i * 23 % 2000) AS u
      FROM generate_series(1, 60000) i) l
ON CONFLICT DO NOTHING;

UPDATE posts p SET comment_count = c.n, last_activity_at = c.last
FROM (SELECT post_id, count(*) AS n, max(created_at) AS last FROM comments GROUP BY post_id) c
WHERE c.post_id = p.id;
UPDATE posts p SET like_count = l.n FROM (SELECT post_id, count(*) AS n FROM post_likes GROUP BY post_id) l WHERE l.post_id = p.id;
UPDATE comments c SET like_count = l.n FROM (SELECT comment_id, count(*) AS n FROM comment_likes GROUP BY comment_id) l WHERE l.comment_id = c.id;

ANALYZE;
