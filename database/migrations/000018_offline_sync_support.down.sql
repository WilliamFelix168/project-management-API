-- Rollback 000018_offline_sync_support
DROP TABLE IF EXISTS sync_idempotency_keys;

DROP TRIGGER IF EXISTS trg_comments_sync_bump ON comments;
DROP TRIGGER IF EXISTS trg_cards_sync_bump ON cards;
DROP TRIGGER IF EXISTS trg_lists_sync_bump ON lists;
DROP TRIGGER IF EXISTS trg_boards_sync_bump ON boards;
DROP FUNCTION IF EXISTS bump_sync_version();

DROP INDEX IF EXISTS idx_project_activity_logs_sync_cursor;
DROP INDEX IF EXISTS idx_project_activity_logs_client_op_id;
ALTER TABLE project_activity_logs
    DROP COLUMN IF EXISTS client_operation_id;

DROP INDEX IF EXISTS idx_comments_sync_cursor;
DROP INDEX IF EXISTS idx_comments_client_local_id;
ALTER TABLE comments
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS client_local_id,
    DROP COLUMN IF EXISTS version;

DROP INDEX IF EXISTS idx_cards_sync_cursor;
DROP INDEX IF EXISTS idx_cards_client_local_id;
ALTER TABLE cards
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS last_modified_fields,
    DROP COLUMN IF EXISTS client_local_id,
    DROP COLUMN IF EXISTS version;

DROP INDEX IF EXISTS idx_lists_sync_cursor;
DROP INDEX IF EXISTS idx_lists_client_local_id;
ALTER TABLE lists
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS client_local_id,
    DROP COLUMN IF EXISTS version;

DROP INDEX IF EXISTS idx_boards_sync_cursor;
DROP INDEX IF EXISTS idx_boards_client_local_id;
ALTER TABLE boards
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS last_modified_fields,
    DROP COLUMN IF EXISTS client_local_id,
    DROP COLUMN IF EXISTS version;
