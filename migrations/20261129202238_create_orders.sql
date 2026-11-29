-- +goose Up
CREATE TABLE orders (
    order_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    date TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    region VARCHAR(200) NOT NULL,
    city VARCHAR(200) NOT NULL,
    street_address VARCHAR(300) NOT NULL,

    points JSONB NOT NULL CHECK (
        jsonb_typeof(points) = 'array'
        AND jsonb_array_length(points) >= 3
    ),
    square NUMERIC(12, 2) NOT NULL CHECK (square > 0),
    price NUMERIC(12, 2) NOT NULL CHECK (price >= 0),

    client_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    master_id BIGINT REFERENCES users(user_id) ON DELETE SET NULL,

    status SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (1, 2, 3, 4, 5, 6)),
    note TEXT,
    mowing_type SMALLINT NOT NULL CHECK (mowing_type IN (1, 2)),
    grass_height SMALLINT NOT NULL CHECK (grass_height IN (1, 2, 3, 4)),
    grass_collection BOOLEAN NOT NULL DEFAULT FALSE,

    exec_start TIMESTAMPTZ NOT NULL,
    exec_end TIMESTAMPTZ NOT NULL,
    payment_status SMALLINT NOT NULL DEFAULT 1 CHECK (payment_status IN (1, 2, 3)),

    CHECK (exec_end > exec_start),
    CHECK (master_id IS NULL OR master_id <> client_id)
);

CREATE INDEX orders_client_id_idx ON orders (client_id);
CREATE INDEX orders_master_id_idx ON orders (master_id);
CREATE INDEX orders_status_idx ON orders (status);
CREATE INDEX orders_exec_start_idx ON orders (exec_start);

COMMENT ON COLUMN orders.status IS
    '1 - В обработке, 2 - Опубликован, 3 - Принят в работу, 4 - Выполняется, 5 - Выполнен, 6 - Не выполнен';
COMMENT ON COLUMN orders.payment_status IS
    '1 - Не оплачен, 2 - Оплачен, 3 - Возврат';
COMMENT ON COLUMN orders.mowing_type IS
    '1 - Грубый, 2 - Бережливый';
COMMENT ON COLUMN orders.grass_height IS
    '1 - до 15 см, 2 - до 50 см, 3 - до 100 см, 4 - более 100 см';

-- +goose Down
DROP TABLE orders;
