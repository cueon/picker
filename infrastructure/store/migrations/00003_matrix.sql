-- +goose Up
-- The matrix of a category (what each AI service said about its top brands),
-- as received, once per snapshot and category. Looked up the first time a
-- category page is opened and kept for the rest of the week.
CREATE TABLE category_matrix (
    snapshot_id BIGINT      NOT NULL REFERENCES snapshot (id) ON DELETE CASCADE,
    slug        TEXT        NOT NULL,
    payload     JSONB       NOT NULL,
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (snapshot_id, slug)
);

-- +goose Down
DROP TABLE category_matrix;
