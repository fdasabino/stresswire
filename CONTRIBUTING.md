# Contributing to Stresswire

Open an issue for a reproducible bug or a proposed change that needs discussion. Include the Stresswire version or commit, OS and architecture, and a minimal example with synthetic data. Use the private channel in the [security policy](SECURITY.md#reporting-vulnerabilities) for vulnerabilities.

Use the Go version in `go.mod` and run `make verify` on macOS or Linux. Run the relevant smoke checks for observable changes. For console changes, install the locked frontend dependencies and run `make web-verify` and `make smoke-browser`. Keep the pull request focused. Describe observable changes, tests executed and any verification gaps. [Engineering instructions](AGENTS.md), [architecture](ARCHITECTURE.md), [verification guide](docs/verification.md)

Changes are contributed under the [Apache License 2.0](LICENSE).
