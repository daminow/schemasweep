CREATE TABLE users (
    id bigserial PRIMARY KEY,
    email varchar(255) NOT NULL,
    legacy_flag boolean
);

CREATE INDEX users_email_idx ON users (email);
