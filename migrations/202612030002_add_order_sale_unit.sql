-- +goose Up
SET LOCAL lock_timeout = '5s';

-- NULL means the historical unit was not recorded. Never infer it from today's cake.
ALTER TABLE shop_order_items ADD COLUMN sale_unit TEXT
    CHECK (sale_unit IN ('KG', 'PIECE'));

-- +goose Down
ALTER TABLE shop_order_items DROP COLUMN sale_unit;
