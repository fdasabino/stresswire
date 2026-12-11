# Managed banking example

Use a fresh checkout state or a fresh private directory for this walkthrough. The example uses loopback ports 8080 for proxy traffic, 8081 for the synthetic bank, and 8082 for management. Stop a running file-mode proxy before starting it.

Start the bank in one terminal.

```sh
go run ./examples/basic
```

Start Stresswire in a second terminal. The first run seeds the `banking-api` service from [bootstrap.yaml](bootstrap.yaml).

```sh
make run-managed
```

In a third terminal, use the generated token. The helper supplies the credential to curl on stdin so it stays out of command arguments.

```sh
base=http://127.0.0.1:8082/api/v1
token_file=.stresswire/management.token
api() {
  printf 'Authorization: Bearer %s\n' "$(cat "$token_file")" |
    curl --noproxy '*' -fsS --header @- "$@"
}
current_revision() {
  api --dump-header - --output /dev/null "$base/status" |
    awk 'tolower($1)=="etag:" {sub(/\r$/, "", $2); print $2}'
}

api "$base/services"
```

Create a disabled scenario, activate it, and query the proxy. The accounts request returns an injected 503. The provider-error request returns a genuine upstream 503.

```sh
api --header "If-Match: $(current_revision)" \
  --header 'Content-Type: application/json' --data-binary '{
    "name": "accounts-outage",
    "service": "banking-api",
    "rules": [{
      "match": {"method": "GET", "path": "/accounts"},
      "fault": {"type": "http_error", "status": 503}
    }]
  }' "$base/scenarios"

api --request POST --header "If-Match: $(current_revision)" \
  "$base/scenarios/accounts-outage/activate"

curl --noproxy '*' -i http://127.0.0.1:8080/banking/accounts
curl --noproxy '*' -i http://127.0.0.1:8080/banking/provider-error
api "$base/metrics"
api "$base/events?limit=20"
```

Deactivate the scenario and retry the accounts request. It returns 200.

```sh
api --request POST --header "If-Match: $(current_revision)" \
  "$base/scenarios/accounts-outage/deactivate"

curl --noproxy '*' -i http://127.0.0.1:8080/banking/accounts
```

Stop the proxy with Ctrl-C in the second terminal and start it again with `make run-managed`. Leave the bank running. Inspect the same catalog and proxy route from the third terminal.

```sh
api "$base/status"
api "$base/scenarios/accounts-outage"
api "$base/config/revisions"
curl --noproxy '*' -i http://127.0.0.1:8080/banking/accounts
```

The scenario remains present and disabled. A fresh run through these steps reaches revision 4. To repeat the walkthrough with fresh state while preserving prior state, start with `make run-managed STATE_DIR=path/to/private-dir` and set `token_file` to that directory’s `management.token`. The automated `make smoke-managed` runs the entire flow in disposable state and requires the three ports to be free.
