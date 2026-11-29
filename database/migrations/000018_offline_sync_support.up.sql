-- ============================================================================
-- Migration: 000018_offline_sync_support
-- Purpose:   Dukungan Offline Mode & Automatic Synchronization (template v2,
--            PostgreSQL adapted):
--            version (optimistic concurrency), client_local_id (pemetaan
--            id lokal klien), deleted_at (soft-delete tombstone),
--            last_modified_fields, dan updated_at pada boards, lists,
--            cards, comments; client_operation_id pada
--            project_activity_logs; tabel idempotency key per user;
--            trigger agar updated_at + version selalu naik pada setiap
--            UPDATE (termasuk dari endpoint REST existing) tanpa mengubah
--            kode aplikasi yang sudah ada.
-- Catatan:   Murni aditif. Tidak ada kolom/tabel existing yang diubah
--            atau dihapus; perilaku endpoint lama tidak berubah.
-- ============================================================================

-- 1. Boards (= project di aplikasi)
ALTER TABLE boards
    ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS client_local_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS last_modified_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE UNIQUE INDEX IF NOT EXISTS idx_boards_client_local_id
    ON boards (client_local_id)
    WHERE client_local_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_boards_sync_cursor
    ON boards (updated_at, internal_id);

-- 2. Lists
ALTER TABLE lists
    ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS client_local_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE UNIQUE INDEX IF NOT EXISTS idx_lists_client_local_id
    ON lists (client_local_id)
    WHERE client_local_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_lists_sync_cursor
    ON lists (updated_at, internal_id);

-- 3. Cards (= task di aplikasi)
ALTER TABLE cards
    ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS client_local_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS last_modified_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE UNIQUE INDEX IF NOT EXISTS idx_cards_client_local_id
    ON cards (client_local_id)
    WHERE client_local_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_cards_sync_cursor
    ON cards (updated_at, internal_id);

-- 4. Comments (komentar kartu)
ALTER TABLE comments
    ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS client_local_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE UNIQUE INDEX IF NOT EXISTS idx_comments_client_local_id
    ON comments (client_local_id)
    WHERE client_local_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_comments_sync_cursor
    ON comments (updated_at, internal_id);

-- 5. Project activity logs: client_operation_id mencegah log ganda saat
--    klien mengulang (retry) operasi sync yang sama.
ALTER TABLE project_activity_logs
    ADD COLUMN IF NOT EXISTS client_operation_id VARCHAR(64);

CREATE UNIQUE INDEX IF NOT EXISTS idx_project_activity_logs_client_op_id
    ON project_activity_logs (client_operation_id)
    WHERE client_operation_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_project_activity_logs_sync_cursor
    ON project_activity_logs (created_at, internal_id);

-- 6. Trigger: setiap UPDATE menaikkan updated_at dan version secara
--    otomatis, sehingga perubahan lewat REST maupun sync sama-sama
--    terdeteksi oleh cursor pull dan optimistic concurrency control.
CREATE OR REPLACE FUNCTION bump_sync_version() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = NOW();
    NEW.version = OLD.version + 1;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_boards_sync_bump ON boards;
CREATE TRIGGER trg_boards_sync_bump
    BEFORE UPDATE ON boards
    FOR EACH ROW EXECUTE FUNCTION bump_sync_version();

DROP TRIGGER IF EXISTS trg_lists_sync_bump ON lists;
CREATE TRIGGER trg_lists_sync_bump
    BEFORE UPDATE ON lists
    FOR EACH ROW EXECUTE FUNCTION bump_sync_version();

DROP TRIGGER IF EXISTS trg_cards_sync_bump ON cards;
CREATE TRIGGER trg_cards_sync_bump
    BEFORE UPDATE ON cards
    FOR EACH ROW EXECUTE FUNCTION bump_sync_version();

DROP TRIGGER IF EXISTS trg_comments_sync_bump ON comments;
CREATE TRIGGER trg_comments_sync_bump
    BEFORE UPDATE ON comments
    FOR EACH ROW EXECUTE FUNCTION bump_sync_version();

-- 7. Idempotency keys: menjamin satu mutasi klien diproses maksimal sekali,
--    dibatasi per user.
CREATE TABLE IF NOT EXISTS sync_idempotency_keys (
    idempotency_key  VARCHAR(128) NOT NULL,
    user_public_id   UUID         NOT NULL,
    entity_type      VARCHAR(32)  NOT NULL,
    operation_type   VARCHAR(16)  NOT NULL,
    entity_public_id UUID         NULL,
    status           VARCHAR(32)  NOT NULL,
    response_json    JSONB        NOT NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    expires_at       TIMESTAMPTZ  NOT NULL DEFAULT (NOW() + INTERVAL '14 days'),
    PRIMARY KEY (idempotency_key, user_public_id)
);

CREATE INDEX IF NOT EXISTS idx_sync_idempotency_expires_at
    ON sync_idempotency_keys (expires_at);
