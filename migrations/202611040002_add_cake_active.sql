-- +goose Up
ALTER TABLE cakes
    ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX cakes_active_created_at_idx ON cakes (is_active, created_at DESC, id);

-- +goose Down
DROP INDEX cakes_active_created_at_idx;
ALTER TABLE cakes DROP COLUMN is_active;
