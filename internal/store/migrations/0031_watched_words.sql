-- Words and phrases watched for in what people write. A post or reply with
-- one is refused, held for a moderator, or shown with the word covered,
-- by the action set on the word.
CREATE TABLE watched_words (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    word       text NOT NULL,
    action     text NOT NULL CHECK (action IN ('block', 'review', 'censor')),
    created_by bigint REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX watched_words_word_key ON watched_words (lower(word));

-- Why a post or reply waits for review, for the moderator who looks at it.
ALTER TABLE posts ADD COLUMN pending_reason text NOT NULL DEFAULT '';
ALTER TABLE comments ADD COLUMN pending_reason text NOT NULL DEFAULT '';
