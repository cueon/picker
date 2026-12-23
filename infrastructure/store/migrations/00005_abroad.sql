-- +goose Up
-- The first places of a category as the AI services answer in another language,
-- as received. One row per language and category, replaced when fetched again.
CREATE TABLE abroad_rank (
    language   TEXT        NOT NULL,
    slug       TEXT        NOT NULL,
    payload    JSONB       NOT NULL,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (language, slug)
);

-- +goose Down
DROP TABLE abroad_rank;
