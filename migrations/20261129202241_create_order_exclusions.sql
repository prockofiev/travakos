-- +goose Up
CREATE TABLE order_exclusions (
    exclusion_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    order_id BIGINT NOT NULL REFERENCES orders(order_id) ON DELETE CASCADE,

    points JSONB NOT NULL CHECK (
        jsonb_typeof(points) = 'array'
        AND jsonb_array_length(points) >= 3
    ),
    square NUMERIC(12, 2) NOT NULL CHECK (square >= 0),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX order_exclusions_order_id_idx ON order_exclusions (order_id);

-- +goose Down
DROP TABLE order_exclusions;
