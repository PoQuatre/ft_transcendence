SET statement_timeout = 0;

CREATE TABLE matches (
    id uuid PRIMARY KEY,
    ended_at timestamptz NOT NULL
);

CREATE TABLE match_players (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    match_id uuid NOT NULL REFERENCES matches (id) ON DELETE CASCADE,
    user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    was_registered boolean NOT NULL,
    kills bigint NOT NULL CHECK (kills >= 0),
    destroyed_resources bigint NOT NULL CHECK (destroyed_resources >= 0),
    deaths bigint NOT NULL CHECK (deaths >= 0),
    total_xp bigint NOT NULL CHECK (total_xp >= 0),
    max_xp bigint NOT NULL CHECK (max_xp >= 0 AND max_xp <= total_xp),
    CHECK (was_registered OR user_id IS NULL),
    UNIQUE (match_id, user_id)
);

CREATE INDEX match_players_user_id_idx ON match_players (user_id, match_id);
