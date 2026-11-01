-- NULL keeps provider defaults for existing and newly configured models.
ALTER TABLE llm_models
 ADD COLUMN temperature double precision CHECK (temperature >= 0 AND temperature <= 2),
 ADD COLUMN top_p double precision CHECK (top_p >= 0 AND top_p <= 1);
