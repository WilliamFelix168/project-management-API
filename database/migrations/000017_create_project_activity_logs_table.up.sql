CREATE TABLE project_activity_logs (
    internal_id BIGSERIAL PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT gen_random_uuid(),
    board_internal_id BIGINT NOT NULL REFERENCES boards(internal_id) ON DELETE CASCADE,
    board_public_id UUID NOT NULL,
    user_internal_id BIGINT NOT NULL REFERENCES users(internal_id) ON DELETE CASCADE,
    user_public_id UUID NOT NULL,
    action_type VARCHAR(64) NOT NULL,
    description TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    CONSTRAINT project_activity_logs_public_id_unique UNIQUE (public_id),
    CONSTRAINT fk_project_activity_logs_board_public_id
        FOREIGN KEY (board_public_id)
            REFERENCES boards(public_id)
            ON DELETE CASCADE
);

CREATE INDEX idx_project_activity_logs_board_created_at
    ON project_activity_logs (board_public_id, created_at DESC);
