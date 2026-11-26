ALTER TABLE llm_models
 ADD COLUMN openrouter_endpoint text NOT NULL DEFAULT '',
 ADD COLUMN openrouter_allow_fallbacks boolean NOT NULL DEFAULT false,
 ADD CHECK (openrouter_endpoint <> '' OR NOT openrouter_allow_fallbacks);
