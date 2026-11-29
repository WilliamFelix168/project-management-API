DROP INDEX IF EXISTS idx_comments_parent_id;
DROP INDEX IF EXISTS idx_comments_card_created_at;

ALTER TABLE comments
    DROP CONSTRAINT IF EXISTS fk_comments_parent_id,
    DROP COLUMN IF EXISTS edited_at,
    DROP COLUMN IF EXISTS reply_to_author,
    DROP COLUMN IF EXISTS parent_id;

ALTER TABLE users
    DROP COLUMN IF EXISTS has_custom_avatar,
    DROP COLUMN IF EXISTS avatar_base64,
    DROP COLUMN IF EXISTS avatar_preset,
    DROP COLUMN IF EXISTS avatar_color,
    DROP COLUMN IF EXISTS bio,
    DROP COLUMN IF EXISTS phone,
    DROP COLUMN IF EXISTS job_role;
