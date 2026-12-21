-- +goose Up
-- The category list (the whole tree with each category's top three brands), as
-- received, once per snapshot. Search reads it instead of asking the API.
CREATE TABLE snapshot_categories (
    snapshot_id BIGINT      PRIMARY KEY REFERENCES snapshot (id) ON DELETE CASCADE,
    payload     JSONB       NOT NULL,
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE snapshot_categories;
