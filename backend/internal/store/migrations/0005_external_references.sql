-- References to files that are not in the analyzed folder, such as skills copied in at deploy time.
-- target_key identifies the missing file: "skill:<name>" for a skill, "file:<path>" otherwise.
CREATE TABLE external_references (
    id                 INTEGER PRIMARY KEY,
    analysis_id        INTEGER NOT NULL REFERENCES analyses (id) ON DELETE CASCADE,
    source_document_id INTEGER NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    target_key         TEXT    NOT NULL,
    target_name        TEXT    NOT NULL,
    target_kind        TEXT    NOT NULL CHECK (target_kind IN ('core', 'workflow', 'skill', 'other')),
    target_path        TEXT    NOT NULL,
    line               INTEGER NOT NULL
);
CREATE INDEX idx_external_references_analysis ON external_references (analysis_id);
