CREATE TABLE IF NOT EXISTS orders (
    id            uuid        PRIMARY KEY,
    customer_name text        NOT NULL,
    total_cents   bigint      NOT NULL CHECK (total_cents >= 0),
    created_at    timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_orders_created_at ON orders (created_at);
