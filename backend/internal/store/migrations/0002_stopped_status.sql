-- Adds the 'stopped' status. SQLite cannot alter a CHECK constraint, so the table is rebuilt.
CREATE TABLE analyses_new (
    id               INTEGER PRIMARY KEY,
    project_id       INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    status           TEXT    NOT NULL CHECK (status IN ('pending', 'running', 'completed', 'failed', 'stopped')),
    extractor        TEXT    NOT NULL,
    error            TEXT    NOT NULL DEFAULT '',
    documents_total  INTEGER NOT NULL DEFAULT 0,
    sections_total   INTEGER NOT NULL DEFAULT 0,
    sections_done    INTEGER NOT NULL DEFAULT 0,
    sections_failed  INTEGER NOT NULL DEFAULT 0,
    directives_total INTEGER NOT NULL DEFAULT 0,
    created_at       TEXT    NOT NULL,
    finished_at      TEXT
);

INSERT INTO analyses_new (id, project_id, status, extractor, error, documents_total, sections_total, sections_done,
                          sections_failed, directives_total, created_at, finished_at)
SELECT id, project_id, status, extractor, error, documents_total, sections_total, sections_done,
       sections_failed, directives_total, created_at, finished_at
FROM analyses;

DROP TABLE analyses;
ALTER TABLE analyses_new RENAME TO analyses;
CREATE INDEX idx_analyses_project ON analyses (project_id);

-- Runs stopped before this status existed were recorded as failed with this exact reason.
UPDATE analyses SET status = 'stopped', error = '' WHERE status = 'failed' AND error = 'Stopped by user';
