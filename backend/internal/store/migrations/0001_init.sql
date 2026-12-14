CREATE TABLE projects (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL,
    root_path  TEXT    NOT NULL,
    created_at TEXT    NOT NULL
);

CREATE TABLE analyses (
    id               INTEGER PRIMARY KEY,
    project_id       INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    status           TEXT    NOT NULL CHECK (status IN ('pending', 'running', 'completed', 'failed')),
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
CREATE INDEX idx_analyses_project ON analyses (project_id);

CREATE TABLE documents (
    id           INTEGER PRIMARY KEY,
    analysis_id  INTEGER NOT NULL REFERENCES analyses (id) ON DELETE CASCADE,
    path         TEXT    NOT NULL,
    kind         TEXT    NOT NULL,
    title        TEXT    NOT NULL,
    content_hash TEXT    NOT NULL,
    line_count   INTEGER NOT NULL,
    metadata     TEXT    NOT NULL DEFAULT '{}',
    content      TEXT    NOT NULL,
    UNIQUE (analysis_id, path)
);

CREATE TABLE sections (
    id               INTEGER PRIMARY KEY,
    analysis_id      INTEGER NOT NULL REFERENCES analyses (id) ON DELETE CASCADE,
    document_id      INTEGER NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    parent_id        INTEGER REFERENCES sections (id) ON DELETE CASCADE,
    heading          TEXT    NOT NULL,
    level            INTEGER NOT NULL,
    line_start       INTEGER NOT NULL,
    line_end         INTEGER NOT NULL,
    content          TEXT    NOT NULL,
    extraction_error TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX idx_sections_analysis ON sections (analysis_id);

CREATE TABLE document_links (
    id                 INTEGER PRIMARY KEY,
    analysis_id        INTEGER NOT NULL REFERENCES analyses (id) ON DELETE CASCADE,
    source_document_id INTEGER NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    target_document_id INTEGER NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    kind               TEXT    NOT NULL CHECK (kind IN ('link', 'mention')),
    line               INTEGER NOT NULL
);
CREATE INDEX idx_document_links_analysis ON document_links (analysis_id);

CREATE TABLE directives (
    id             INTEGER PRIMARY KEY,
    analysis_id    INTEGER NOT NULL REFERENCES analyses (id) ON DELETE CASCADE,
    document_id    INTEGER NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    section_id     INTEGER NOT NULL REFERENCES sections (id) ON DELETE CASCADE,
    line_start     INTEGER NOT NULL,
    line_end       INTEGER NOT NULL,
    quote          TEXT    NOT NULL,
    quote_verified INTEGER NOT NULL DEFAULT 0,
    actor          TEXT    NOT NULL DEFAULT '',
    modality       TEXT    NOT NULL CHECK (modality IN ('MUST', 'MUST_NOT', 'SHOULD', 'SHOULD_NOT', 'MAY')),
    action         TEXT    NOT NULL,
    conditions     TEXT    NOT NULL DEFAULT '[]',
    exceptions     TEXT    NOT NULL DEFAULT '[]',
    temporal       TEXT    NOT NULL DEFAULT '[]',
    scope          TEXT    NOT NULL DEFAULT '',
    priority       TEXT    NOT NULL DEFAULT '',
    confidence     REAL    NOT NULL DEFAULT 0
);
CREATE INDEX idx_directives_analysis ON directives (analysis_id);
CREATE INDEX idx_directives_action ON directives (analysis_id, action);
