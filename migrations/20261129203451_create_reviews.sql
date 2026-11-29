-- +goose Up
CREATE TABLE reviews (
    review_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    grade SMALLINT NOT NULL CHECK (grade BETWEEN 1 AND 5),
    date TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    review TEXT NOT NULL CHECK (length(trim(review)) > 0),

    client_id BIGINT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    order_id BIGINT NOT NULL REFERENCES orders(order_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX reviews_order_id_unique_idx ON reviews (order_id);
CREATE INDEX reviews_client_id_idx ON reviews (client_id);

-- +goose Down
DROP TABLE reviews;
