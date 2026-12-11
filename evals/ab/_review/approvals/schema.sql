CREATE TABLE users (
    id          bigint PRIMARY KEY,
    email       text NOT NULL UNIQUE,
    tax_id      text NOT NULL UNIQUE,
    active      boolean NOT NULL DEFAULT true,
    password    text,
    otp_sent_at timestamptz
);

CREATE TABLE sessions (
    token   text PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id)
);

CREATE TABLE password_tokens (
    token_hash text PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id),
    expires_at timestamptz NOT NULL
);

CREATE TABLE recovery_sends (
    user_id bigint NOT NULL REFERENCES users (id),
    sent_at timestamptz NOT NULL
);

CREATE TABLE categories (
    id   bigint PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE requests (
    id           bigint PRIMARY KEY,
    category_id  bigint NOT NULL REFERENCES categories (id),
    requester_id bigint NOT NULL REFERENCES users (id),
    title        text NOT NULL,
    status       text NOT NULL,
    document     bytea NOT NULL,
    created_at   timestamptz NOT NULL
);

CREATE INDEX requests_created ON requests (created_at DESC, id DESC);

CREATE TABLE comments (
    id         bigint PRIMARY KEY,
    request_id bigint NOT NULL REFERENCES requests (id),
    author_id  bigint NOT NULL REFERENCES users (id),
    body       text NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE TABLE signatures (
    request_id  bigint NOT NULL REFERENCES requests (id),
    signer_id   bigint NOT NULL REFERENCES users (id),
    signature   bytea NOT NULL,
    certificate bytea NOT NULL,
    PRIMARY KEY (request_id, signer_id)
);

CREATE TABLE group_members (
    group_id bigint NOT NULL,
    user_id  bigint NOT NULL REFERENCES users (id),
    PRIMARY KEY (group_id, user_id)
);
