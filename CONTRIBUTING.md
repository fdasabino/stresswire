# Contributing to Stresswire

Read [the architecture](ARCHITECTURE.md), [the roadmap](ROADMAP.md), and [the engineering instructions](AGENTS.md). Keep changes scoped to an independently verifiable outcome and include synthetic coverage for new observable behaviour.

Run `make lint test test-race build` before submitting changes. Use `make workload` for the asserted integration workload and `make benchmark` for performance measurements. Describe the affected configuration or API behaviour and record any validation you could not run.

Changes are contributed under the [Apache License 2.0](LICENSE).
