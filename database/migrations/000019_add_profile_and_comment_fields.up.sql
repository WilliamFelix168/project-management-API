ALTER TABLE users
    ADD COLUMN IF NOT EXISTS job_role VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS phone VARCHAR(50) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS bio TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS avatar_color BIGINT NOT NULL DEFAULT 4281621447,
    ADD COLUMN IF NOT EXISTS avatar_preset VARCHAR(32) NOT NULL DEFAULT 'initials',
    ADD COLUMN IF NOT EXISTS avatar_base64 TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS has_custom_avatar BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE comments
    ADD COLUMN IF NOT EXISTS parent_id UUID NULL,
    ADD COLUMN IF NOT EXISTS reply_to_author VARCHAR(255) NULL,
    ADD COLUMN IF NOT EXISTS edited_at TIMESTAMP NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'fk_comments_parent_id'
    ) THEN
        ALTER TABLE comments
            ADD CONSTRAINT fk_comments_parent_id
            FOREIGN KEY (parent_id)
            REFERENCES comments(public_id)
            ON DELETE CASCADE;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_comments_card_created_at
    ON comments (card_internal_id, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_comments_parent_id
    ON comments (parent_id);
