-- Badges, gold, silver or bronze. Administrators give them by hand, or a
-- rule gives one to everyone who reaches its threshold: so many posts,
-- replies or likes received, or days since joining. A badge once given
-- stays until taken back by hand.
CREATE TABLE badges (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    tier        text NOT NULL CHECK (tier IN ('gold', 'silver', 'bronze')),
    rule        text NOT NULL DEFAULT '' CHECK (rule IN ('', 'posts', 'replies', 'likes_received', 'days')),
    threshold   integer NOT NULL DEFAULT 0 CHECK (threshold >= 0),
    enabled     boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX badges_name_key ON badges (lower(name));

CREATE TABLE user_badges (
    badge_id   bigint NOT NULL REFERENCES badges (id) ON DELETE CASCADE,
    user_id    bigint NOT NULL REFERENCES users (id),
    granted_by bigint REFERENCES users (id),
    reason     text NOT NULL DEFAULT '',
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (badge_id, user_id)
);
CREATE INDEX user_badges_user_idx ON user_badges (user_id, granted_at);

INSERT INTO badges (name, description, tier, rule, threshold) VALUES
    ('初来乍到', '发表了第一篇帖子', 'bronze', 'posts', 1),
    ('热心回复', '回复了 10 次', 'bronze', 'replies', 10),
    ('有问必答', '回复了 100 次', 'silver', 'replies', 100),
    ('受人喜爱', '帖子和回复共获得 50 个赞', 'silver', 'likes_received', 50),
    ('社区支柱', '帖子和回复共获得 500 个赞', 'gold', 'likes_received', 500),
    ('老朋友', '加入社区满一年', 'silver', 'days', 365);
