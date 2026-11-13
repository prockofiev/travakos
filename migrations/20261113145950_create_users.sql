-- +goose Up
CREATE TABLE users (
    user_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,

    last_name VARCHAR(100) NOT NULL,
    first_name VARCHAR(100) NOT NULL,
    middle_name VARCHAR(100),

    phone VARCHAR(20) NOT NULL,
    email VARCHAR(254) NOT NULL,
    hash_password TEXT NOT NULL,

    role SMALLINT NOT NULL CHECK (role IN (1, 2, 3))
);

CREATE UNIQUE INDEX users_email_unique_idx
ON users (LOWER(email));

CREATE UNIQUE INDEX users_phone_unique_idx
ON users (phone);

-- +goose Down
DROP TABLE users;