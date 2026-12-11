# SQLite persistence and migrations

Managed mode uses the CGO-free `modernc.org/sqlite` driver through `database/sql`. The selection, packaging trade-offs, upstream references and alternatives are recorded in [ADR 0003](adr/0003-sqlite-driver.md).

## Ownership and durability

Use one Stresswire process per database and store it on a local filesystem. SQLite uses one persistent connection with foreign keys, exclusive WAL mode, FULL synchronous commits, a 1-second busy timeout, automatic checkpoints every 256 pages, and a 1 MiB journal size target after reuse or checkpoint. The target is not a hard cap on an active WAL transaction. The database uses 4 KiB pages and a 48 MiB page-count limit. Its managed catalog also fits within a 1 MiB YAML export. Revision metadata is pruned to the newest 256 entries in the same commit as the catalog. SQLite can reuse freed pages without immediately reducing file size.

The schema stores current services, scenarios, and ordered fault rules. It enforces unique identifiers and routes, foreign keys, one enabled scenario per service, valid bool and ordinal values, and JSON fault object integrity. Fault rule bodies are synthetic, operator-authored configuration. Raw request or upstream response data, headers, browser sessions, access tokens and event history are excluded. Revisions retain their UTC timestamp, action and optional resource ID. Historical catalog bodies and undo are outside this model.

## Migrations and recovery

Startup verifies the database ownership and schema version. A fresh database receives migrations 1 and 2, the application identifier, `PRAGMA user_version` and migration timestamps in one transaction. Schema 1 databases from Checkpoints B and C receive migration 2 transactionally. Databases owned by other applications or with newer schema versions are rejected. Failed application or migration rolls back. The normal connection acquires its exclusive write lock before admitting management traffic.

On successful mutation, SQLite commits first and the proxy publishes the prepared configuration. A confirmed rollback leaves the old revision active. If the commit reports an error, Stresswire checks the stored revision under the writer lock. An unresolved disk outcome closes both listeners and requires a restart from the database. Restart also handles a process exit in the commit-to-publication interval. See the [configuration lifecycle](configuration-lifecycle.md).

To move or back up configuration, use the authenticated YAML export. For a database-level backup, stop Stresswire cleanly before copying the database and preserve any SQLite sidecars that remain. Keep the token file separate from catalog backups and protect both with a private directory. On POSIX, the directory must deny group and other access and the file must be a private regular file. On Windows, apply equivalent directory and file ACLs.


## Resilience history

Migration 2 adds current test suites, up to 64 suite revision snapshots, and up to 64 run records. Suite revisions and run IDs are independent monotonic safe integers. Definition and run writes respect the single-connection SQLite strategy. Each admission transaction checks the referenced suite revision again, reserves the only active slot and saves the full plan. A run retains its own immutable authored definition when the suite changes or is deleted. Limits are 32 KiB per definition and 256 KiB per run report under the 48 MiB page ceiling.

Run progress is saved after each completed step, with terminal cleanup persisted on completion. Startup reconciles any queued or running row after process interruption. Since activation is private and volatile, restart needs no compensating change to the catalog. See [execution cleanup and reporting](resilience-testing.md#state-ownership-and-limits).
