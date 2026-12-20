-- Git projects: where each clone came from. A project without a row here is a local folder.
-- token_encrypted is AES-GCM ciphertext (see internal/secret); the key is kept outside the database.
CREATE TABLE project_repositories (
    project_id       INTEGER PRIMARY KEY REFERENCES projects (id) ON DELETE CASCADE,
    url              TEXT    NOT NULL,
    requested_branch TEXT    NOT NULL DEFAULT '',
    branch           TEXT    NOT NULL DEFAULT '',
    commit_sha       TEXT    NOT NULL DEFAULT '',
    username         TEXT    NOT NULL DEFAULT '',
    token_encrypted  TEXT    NOT NULL DEFAULT '',
    synced_at        TEXT    NOT NULL
);
