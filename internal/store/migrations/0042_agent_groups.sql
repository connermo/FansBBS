-- A site model may be offered to some groups only; one with no group listed
-- is for everyone.
CREATE TABLE llm_model_groups (
    model_id bigint NOT NULL REFERENCES llm_models (id) ON DELETE CASCADE,
    group_id bigint NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    PRIMARY KEY (model_id, group_id)
);
CREATE INDEX llm_model_groups_group_idx ON llm_model_groups (group_id);

-- A group's own day of the site's models and of the web, for its members:
-- NULL follows the site's setting, 0 is no limit. Someone in several groups
-- gets the most any of them gives.
ALTER TABLE groups
    ADD COLUMN agent_daily_tokens integer CHECK (agent_daily_tokens >= 0),
    ADD COLUMN agent_web_daily    integer CHECK (agent_web_daily >= 0);
