# Basic loopback example

From the repository root, run `go run ./examples/basic` in one terminal and `make run` in another. The synthetic dependency listens on port 8081 and Stresswire listens on port 8080.

```sh
curl -i http://127.0.0.1:8080/banking/accounts
curl -i http://127.0.0.1:8080/banking/injected-outage
curl -i http://127.0.0.1:8080/banking/provider-error
curl -i http://127.0.0.1:8080/banking/injected-limit
curl -i http://127.0.0.1:8080/banking/injected-json
curl -i http://127.0.0.1:8080/banking/injected-replacement
```

| Request | Expected status | Stresswire outcome |
| --- | --- | --- |
| `accounts` | 200 with synthetic account data | `forwarded` |
| `injected-outage` | 503 | `injected`, `fault=http_error` |
| `provider-error` | 503 with the synthetic provider's error | `upstream_error` |
| `injected-limit` | 429 with `Retry-After: 7` | `injected`, `fault=rate_limit` |
| `injected-json` | 200 with invalid JSON | `injected`, `fault=malformed_json` |
| `injected-replacement` | 202 with configured JSON | `injected`, `fault=response_replacement` |

Logs go to standard error. Each line contains a request ID, a sanitised route, method, status, duration, and outcome. Upstream time is available on forwarded requests. With only these six calls, the shutdown counters should show six total, two forwarded, four injected, one upstream error, and zero cancellations. Set `enabled: false` in a copy of the config and restart to forward the injection paths to the upstream, which returns 404 for those paths.
