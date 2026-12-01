-- +goose Up
ALTER TABLE content ADD CONSTRAINT content_content_id_creator_id_key UNIQUE (content_id, creator_id);
ALTER TABLE platform_accounts ADD CONSTRAINT platform_accounts_platform_account_id_user_id_key UNIQUE (platform_account_id, user_id);

CREATE TABLE posts (
    post_id BIGSERIAL PRIMARY KEY,
    owner_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    content_id BIGINT NOT NULL,
    platform_account_id BIGINT NOT NULL,
    caption TEXT NOT NULL CHECK (char_length(caption) <= 2200),
    status TEXT NOT NULL CHECK (status IN ('published', 'failed')),
    external_post_id TEXT,
    failure_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (content_id, owner_id) REFERENCES content (content_id, creator_id) ON DELETE CASCADE,
    FOREIGN KEY (platform_account_id, owner_id) REFERENCES platform_accounts (platform_account_id, user_id) ON DELETE CASCADE,
    CONSTRAINT posts_outcome_check CHECK (
        (status = 'published' AND external_post_id IS NOT NULL AND external_post_id ~ '[^[:space:]]' AND failure_reason IS NULL) OR
        (status = 'failed' AND external_post_id IS NULL AND failure_reason IS NOT NULL AND failure_reason ~ '[^[:space:]]')
    )
);

CREATE INDEX posts_owner_id_idx ON posts (owner_id);
CREATE INDEX posts_content_id_idx ON posts (content_id);
CREATE INDEX posts_platform_account_id_idx ON posts (platform_account_id);
CREATE UNIQUE INDEX posts_active_destination_key ON posts (content_id, platform_account_id) WHERE status <> 'failed';

-- +goose Down
DROP TABLE posts;
ALTER TABLE platform_accounts DROP CONSTRAINT platform_accounts_platform_account_id_user_id_key;
ALTER TABLE content DROP CONSTRAINT content_content_id_creator_id_key;
