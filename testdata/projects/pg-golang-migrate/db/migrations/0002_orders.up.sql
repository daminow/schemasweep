BEGIN;

CREATE TABLE orders (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id),
    note text DEFAULT 'n/a; pending'
);

COMMIT;
