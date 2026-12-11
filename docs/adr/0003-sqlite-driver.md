# ADR 0003 · SQLite driver and connection ownership

Status: Accepted design for Checkpoint B

Use `modernc.org/sqlite` v1.64.0, a maintained BSD-3-Clause Go port reporting SQLite 3.54.1 on its supported platforms. It exposes `database/sql`, supports macOS, Linux and Windows on the primary distribution architectures, and builds without CGO. Pin its published module graph. Scan Go dependencies and track SQLite upstream security updates separately, since Go advisory coverage does not guarantee embedded SQLite coverage. [Driver documentation and platforms](https://pkg.go.dev/modernc.org/sqlite@v1.64.0), [release history](https://pkg.go.dev/modernc.org/sqlite?tab=versions), [SQLite release history](https://sqlite.org/changes.html)

| Considered driver | Trade-off |
| --- | --- |
| `modernc.org/sqlite` | Transpiled SQLite and a larger Go module graph. The maintainer documents CPU overhead relative to native SQLite for some workloads. Management writes are off the proxy hot path. |
| `mattn/go-sqlite3` | Maintained MIT-licensed driver with native SQLite execution. CGO and a target toolchain add cross-build complexity. |
| `ncruces/go-sqlite3` | Maintained MIT-licensed CGO-free bindings using a translated SQLite build. A suitable alternative. Checkpoint B keeps a single selected driver and makes no comparative performance claims without a local benchmark. |

See the [mattn driver requirements](https://github.com/mattn/go-sqlite3) and [ncruces driver documentation](https://github.com/ncruces/go-sqlite3).

Allow one Stresswire process per database. Use one persistent SQL connection with foreign keys, exclusive locking in WAL mode, FULL synchronous commits, a bounded busy timeout and automatic WAL checkpoints. Apply schema migrations and their version markers transactionally. Maintain a database page limit and a bounded revision metadata history. Persist the current catalog in constrained tables for services, scenarios and ordered fault rules. Parameterise writes. Persist neither request telemetry nor management credentials. [SQLite PRAGMA reference](https://www.sqlite.org/pragma.html)
