-- Sample bookstore schema for the transaction manager demo.

CREATE TABLE authors (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE books (
    id          BIGSERIAL PRIMARY KEY,
    isbn        TEXT   NOT NULL UNIQUE,
    title       TEXT   NOT NULL,
    author_id   BIGINT NOT NULL REFERENCES authors (id),
    price_cents BIGINT NOT NULL CHECK (price_cents >= 0)
);

-- quantity >= 0 makes overselling fail inside the transaction (SQLSTATE 23514).
CREATE TABLE stock (
    book_id    BIGINT PRIMARY KEY REFERENCES books (id),
    quantity   INT         NOT NULL CHECK (quantity >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id             BIGSERIAL PRIMARY KEY,
    customer_email TEXT        NOT NULL,
    total_cents    BIGINT      NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE order_items (
    order_id    BIGINT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    book_id     BIGINT NOT NULL REFERENCES books (id),
    quantity    INT    NOT NULL CHECK (quantity > 0),
    price_cents BIGINT NOT NULL,
    PRIMARY KEY (order_id, book_id)
);
