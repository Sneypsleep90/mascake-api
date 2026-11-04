-- +goose Up
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('CUSTOMER', 'SELLER')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX users_email_lower_unique ON users (lower(email));

CREATE TABLE cakes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seller_id UUID NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL,
    price NUMERIC(12, 2) NOT NULL CHECK (price > 0),
    currency_code CHAR(3) NOT NULL,
    image_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_cakes_seller FOREIGN KEY (seller_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT cakes_id_seller_unique UNIQUE (id, seller_id)
);

CREATE INDEX cakes_seller_created_at_idx ON cakes (seller_id, created_at DESC);

CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    cake_id UUID NOT NULL,
    customer_id UUID NOT NULL,
    seller_id UUID NOT NULL,
    price NUMERIC(12, 2) NOT NULL CHECK (price > 0),
    status TEXT NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW', 'ACCEPTED', 'REJECTED', 'COMPLETED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_orders_cake_seller FOREIGN KEY (cake_id, seller_id)
        REFERENCES cakes (id, seller_id) ON DELETE RESTRICT,
    CONSTRAINT fk_orders_customer FOREIGN KEY (customer_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT fk_orders_seller FOREIGN KEY (seller_id) REFERENCES users (id) ON DELETE RESTRICT
);

CREATE INDEX orders_customer_created_at_idx ON orders (customer_id, created_at DESC);
CREATE INDEX orders_seller_created_at_idx ON orders (seller_id, created_at DESC);

-- +goose Down
DROP TABLE orders;
DROP TABLE cakes;
DROP TABLE users;
