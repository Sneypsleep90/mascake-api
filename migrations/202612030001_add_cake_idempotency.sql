-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE shop_idempotency_results (
    actor_id UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    operation TEXT NOT NULL CHECK (operation = 'CREATE_CAKE'),
    idempotency_key UUID NOT NULL,
    request_hash TEXT NOT NULL CHECK (length(request_hash) = 64),
    response JSONB NOT NULL CHECK (jsonb_typeof(response) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (actor_id, operation, idempotency_key)
);

-- +goose Down
DROP TABLE shop_idempotency_results;
