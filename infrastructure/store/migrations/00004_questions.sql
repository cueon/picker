-- +goose Up
-- The questions GenRank asked the AI services about each category, kept so a
-- phrase like "신생아" can be matched to the categories people asked about it.
-- They change rarely, so they are fetched once and refreshed about monthly, and
-- they do not belong to a weekly snapshot.
CREATE TABLE category_questions (
    category   TEXT        PRIMARY KEY,
    questions  JSONB       NOT NULL,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE category_questions;
