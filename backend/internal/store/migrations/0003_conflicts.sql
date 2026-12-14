-- Conflict detection: per-analysis progress counters and the detected conflicts.
ALTER TABLE analyses ADD COLUMN conflict_checks_total INTEGER NOT NULL DEFAULT 0;
ALTER TABLE analyses ADD COLUMN conflict_checks_done INTEGER NOT NULL DEFAULT 0;
ALTER TABLE analyses ADD COLUMN conflict_checks_failed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE analyses ADD COLUMN conflicts_total INTEGER NOT NULL DEFAULT 0;

-- first_directive_id is always the smaller ID, so each pair and kind is stored once.
CREATE TABLE conflicts (
    id                  INTEGER PRIMARY KEY,
    analysis_id         INTEGER NOT NULL REFERENCES analyses (id) ON DELETE CASCADE,
    first_directive_id  INTEGER NOT NULL REFERENCES directives (id) ON DELETE CASCADE,
    second_directive_id INTEGER NOT NULL REFERENCES directives (id) ON DELETE CASCADE,
    kind                TEXT    NOT NULL CHECK (kind IN ('opposing_modality', 'incompatible_actions', 'temporal_order', 'precedence')),
    verdict             TEXT    NOT NULL CHECK (verdict IN ('conflict', 'possible')),
    explanation         TEXT    NOT NULL DEFAULT '',
    resolution          TEXT    NOT NULL DEFAULT '',
    confidence          REAL    NOT NULL DEFAULT 0,
    detector            TEXT    NOT NULL,
    CHECK (first_directive_id < second_directive_id),
    UNIQUE (first_directive_id, second_directive_id, kind)
);

CREATE INDEX idx_conflicts_analysis ON conflicts (analysis_id);
