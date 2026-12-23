-- +goose Up
-- The short list of places for one region and one kind of place (cafes, study
-- cafes, campsites, golf courses), as the AI services named them. One row per
-- pair, replaced when fetched again.
CREATE TABLE place_board (
    region     TEXT        NOT NULL,
    leaf       TEXT        NOT NULL,
    payload    JSONB       NOT NULL,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (region, leaf)
);

-- +goose Down
DROP TABLE place_board;
