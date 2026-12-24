CREATE TABLE IF NOT EXISTS users (
    login TEXT PRIMARY KEY,
    hash BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS docs (
    id TEXT PRIMARY KEY,
    owner TEXT NOT NULL REFERENCES users(login),
    name TEXT NOT NULL,
    mime TEXT NOT NULL,
    file INTEGER NOT NULL,
    public INTEGER NOT NULL,
    created TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    grants TEXT NOT NULL,
    body BLOB,
    extra TEXT
);
CREATE INDEX IF NOT EXISTS ordered ON docs(owner, name, created, id);
