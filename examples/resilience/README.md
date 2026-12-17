# Managed banking API walkthrough

This historical retry suite uses **legacy** intent. For an explicit verified case, follow the [banking recipe](recipes/README.md). For this walkthrough use Go 1.27.5, Make, curl and a POSIX shell in the checkout root with fresh private project state.

Start the sample application and its synthetic banking dependency in a terminal.

```sh
go run ./examples/resilience
```

Start Stresswire in a second terminal. The test database needs its own private directory.

```sh
make build
mkdir -p -m 700 .stresswire/resilience
./bin/stresswire start --db .stresswire/resilience/stresswire.db \
  --config examples/resilience/bootstrap.yaml \
  --targets examples/resilience/targets.yaml
```

In a third terminal, use the local operator token. The helper sends it as a header from stdin.

```sh
api() {
  printf 'Authorization: Bearer %s\n' "$(cat .stresswire/resilience/management.token)" |
    curl -q --noproxy '*' -fsS --header @- "$@"
}
base=http://127.0.0.1:8082/api/v1
api --request POST --header 'Content-Type: application/yaml' \
  --data-binary @examples/resilience/suite.yaml "$base/test-definitions/validate"
api --request POST --header 'Content-Type: application/yaml' \
  --data-binary @examples/resilience/suite.yaml "$base/test-definitions/import"
api --include "$base/test-suites/account-resilience"
```

Use the ETag returned for the suite and set `revision` to that value, including its quotes. Each start returns a run ID. Inspect the run until it reaches its terminal state before starting the next.

```sh
revision='"suite-1"'
api --request POST --header "If-Match: $revision" \
  "$base/test-suites/account-resilience/tests/fallback-and-recovery/run"
api "$base/test-runs/1"
api "$base/test-runs/1/report"

api --request POST --header "If-Match: $revision" \
  "$base/test-suites/account-resilience/tests/deliberately-wrong-contract/run"
api "$base/test-runs/2"
api "$base/test-runs/2/report"
```

The example application tries the banking dependency twice within a 250 ms budget. It returns an HTTP 200 fallback for the outage and resumes its live response after restoration. The first test checks the fallback and recovery using application and proxy evidence. The second sees the same injection but fails because it explicitly expects a 503 from the application. Use the run IDs in the admission responses if the database already contains history.

Stop both servers with Ctrl+C. The private directory retains the database and token. `make smoke-resilience` verifies both outcomes against the compiled executable using disposable SQLite state and synthetic services.
