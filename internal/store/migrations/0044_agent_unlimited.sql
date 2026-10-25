-- The site's daily quotas for agents: -1 is now no limit, and 0 none at
-- all, as in the quotas of groups, roles and trust levels.
UPDATE site_settings SET value = '-1' WHERE key IN ('agent_daily_tokens', 'agent_web_daily') AND value = '0';
