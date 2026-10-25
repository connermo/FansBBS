-- Daily quotas by role (moderator, admin) and by trust level (0 to 4), as
-- groups have theirs: NULL follows the site's setting.
-- Someone gets the most of what their groups, role and trust level give.
CREATE TABLE agent_quotas (
    kind         text NOT NULL CHECK (kind IN ('role', 'trust')),
    ref          text NOT NULL,
    daily_tokens integer CHECK (daily_tokens >= -1),
    web_daily    integer CHECK (web_daily >= -1),
    PRIMARY KEY (kind, ref)
);

-- A site model may also be offered by role, and from a trust level up.
-- Offered to no group, no role and no trust level, it is for everyone;
-- otherwise to whoever matches any of them.
ALTER TABLE llm_models
    ADD COLUMN roles     text[] NOT NULL DEFAULT '{}',
    ADD COLUMN min_trust smallint CHECK (min_trust BETWEEN 0 AND 4);

-- In a group's, role's or trust level's own quota, -1 is no limit and 0 is
-- none at all.
ALTER TABLE groups DROP CONSTRAINT groups_agent_daily_tokens_check, DROP CONSTRAINT groups_agent_web_daily_check;
ALTER TABLE groups
    ADD CONSTRAINT groups_agent_daily_tokens_check CHECK (agent_daily_tokens >= -1),
    ADD CONSTRAINT groups_agent_web_daily_check CHECK (agent_web_daily >= -1);
