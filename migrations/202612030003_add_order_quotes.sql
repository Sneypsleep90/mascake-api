-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE shop_order_quotes (
    id UUID PRIMARY KEY,
    customer_id UUID NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    request_hash TEXT NOT NULL CHECK (length(request_hash) = 64),
    calculation JSONB NOT NULL CHECK (jsonb_typeof(calculation) = 'object'),
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > created_at)
);
CREATE INDEX shop_order_quotes_expiry_idx ON shop_order_quotes (expires_at);

-- Legacy orders keep a NULL quote reference and their original date_time TEXT/hash.
ALTER TABLE shop_orders ADD COLUMN quote_id UUID REFERENCES shop_order_quotes (id) ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE shop_orders DROP COLUMN quote_id;
DROP TABLE shop_order_quotes;
