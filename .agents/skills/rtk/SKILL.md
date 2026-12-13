---
name: rtk
description: Use RTK (Rust Token Killer) to compact large repository searches, source previews and Git history while exploring Stresswire. Use direct commands for verification and exact output.
---

# RTK for Stresswire

Use the installed [RTK CLI](https://github.com/rtk-ai/rtk) explicitly for noisy exploratory reads. Check `rtk --version` if availability is uncertain. Fall back to the underlying tools if RTK is missing or a flag is unsupported.

Choose the smallest useful preview from the repository root.

```sh
rtk rg -n 'ReverseProxy' internal/proxy
rtk read --max-lines 40 internal/resilience/runner.go
rtk git log --oneline -10 -- cmd/stresswire
```

A structural preview can omit function bodies, and grouped searches can truncate matches. Read the relevant source directly before editing or citing lines. Use plain `rg` for exhaustive searches and plain `git diff` for final patch review.

Follow [engineering verification](../../../docs/verification.md). Run tests, builds, scans, benchmarks and CI checks directly so failures, counters and exit statuses remain visible. Keep RTK optional and local to individual commands. Hook installation, custom filter trust and model-backed pipelines require a separate request.
