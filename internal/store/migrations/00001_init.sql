-- +goose Up
CREATE TABLE snapshot (
    id          BIGSERIAL PRIMARY KEY,
    week        TEXT        NOT NULL,
    status      TEXT        NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done')),
    categories  INT         NOT NULL DEFAULT 0,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ
);

-- One unfinished snapshot per week, so a restart resumes instead of duplicating.
CREATE UNIQUE INDEX snapshot_running_week ON snapshot (week) WHERE status = 'running';

-- The API response is stored exactly as received.
CREATE TABLE ranking_raw (
    snapshot_id BIGINT      NOT NULL REFERENCES snapshot (id) ON DELETE CASCADE,
    slug        TEXT        NOT NULL,
    payload     JSONB       NOT NULL,
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (snapshot_id, slug)
);

-- +goose Down
DROP TABLE ranking_raw;
DROP TABLE snapshot;
