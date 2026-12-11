CREATE TABLE resilience_revisions (
    revision INTEGER PRIMARY KEY AUTOINCREMENT CHECK (revision BETWEEN 1 AND 9007199254740991),
    suite TEXT NOT NULL CHECK (length(suite) BETWEEN 1 AND 63),
    created_at TEXT NOT NULL,
    definition BLOB NOT NULL CHECK (length(definition) <= 32768 AND json_valid(CAST(definition AS TEXT)))
) STRICT;

CREATE TABLE resilience_suites (
    id TEXT PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 63),
    revision INTEGER NOT NULL UNIQUE CHECK (revision BETWEEN 1 AND 9007199254740991),
    definition BLOB NOT NULL CHECK (length(definition) <= 32768 AND json_valid(CAST(definition AS TEXT)))
) STRICT;

CREATE TABLE resilience_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT CHECK (id BETWEEN 1 AND 9007199254740991),
    suite TEXT NOT NULL CHECK (length(suite) BETWEEN 1 AND 63),
    definition_revision INTEGER NOT NULL CHECK (definition_revision BETWEEN 1 AND 9007199254740991),
    state TEXT NOT NULL CHECK (state IN ('queued','running','passed','failed','cancelled','timed_out','execution_error','inconclusive')),
    queued_at TEXT NOT NULL,
    completed_at TEXT,
    duration_ns INTEGER NOT NULL DEFAULT 0 CHECK (duration_ns >= 0),
    cleanup TEXT NOT NULL CHECK (cleanup IN ('pending','released','released_on_restart')),
    report BLOB NOT NULL CHECK (length(report) <= 262144 AND json_valid(CAST(report AS TEXT))),
    CHECK ((state IN ('queued', 'running') AND completed_at IS NULL AND cleanup = 'pending') OR
           (state NOT IN ('queued', 'running') AND completed_at IS NOT NULL AND cleanup <> 'pending'))
) STRICT;
CREATE UNIQUE INDEX resilience_one_active ON resilience_runs((1)) WHERE state IN ('queued', 'running');
