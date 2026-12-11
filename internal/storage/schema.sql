CREATE TABLE schema_migrations (
    version INTEGER PRIMARY KEY CHECK (version > 0),
    applied_at TEXT NOT NULL
) STRICT;

CREATE TABLE revisions (
    id INTEGER PRIMARY KEY CHECK (id BETWEEN 1 AND 9007199254740991),
    changed_at TEXT NOT NULL,
    action TEXT NOT NULL CHECK (length(action) BETWEEN 1 AND 32),
    resource TEXT NOT NULL CHECK (length(resource) <= 63)
) STRICT;

CREATE TABLE services (
    name TEXT PRIMARY KEY NOT NULL CHECK (length(name) BETWEEN 1 AND 63),
    ordinal INTEGER NOT NULL UNIQUE CHECK (ordinal BETWEEN 0 AND 127),
    route TEXT NOT NULL UNIQUE CHECK (length(route) BETWEEN 1 AND 256),
    upstream TEXT NOT NULL CHECK (length(upstream) > 0),
    timeout_ns INTEGER CHECK (timeout_ns BETWEEN 1 AND 300000000000)
) STRICT;

CREATE TABLE scenarios (
    name TEXT PRIMARY KEY NOT NULL CHECK (length(name) BETWEEN 1 AND 63),
    ordinal INTEGER NOT NULL UNIQUE CHECK (ordinal BETWEEN 0 AND 127),
    service TEXT NOT NULL REFERENCES services(name) ON DELETE RESTRICT,
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    seed INTEGER
) STRICT;

CREATE UNIQUE INDEX one_active_scenario ON scenarios(service) WHERE enabled = 1;

CREATE TABLE fault_rules (
    scenario TEXT NOT NULL REFERENCES scenarios(name) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL CHECK (ordinal BETWEEN 0 AND 255),
    method TEXT NOT NULL CHECK (length(method) <= 32),
    path TEXT NOT NULL,
    fault TEXT NOT NULL CHECK (json_valid(fault) AND json_type(fault) = 'object'),
    PRIMARY KEY (scenario, ordinal)
) STRICT;
