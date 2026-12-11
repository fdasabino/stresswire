# Stresswire

**Break things before they break you.**

Stresswire is a local HTTP reverse proxy for testing application behaviour when configured dependencies fail. It forwards to HTTP or HTTPS upstreams and can inject HTTP errors, delays, simulated 429 responses, custom synthetic responses, and malformed JSON. YAML configures routing and scenarios. JSON logs attribute synthetic faults and genuine upstream outcomes.

## Run the local example

Use Go 1.27.5 or later, Make, and curl. The first build downloads the pinned YAML decoder if it is missing from your Go module cache. The running example uses only loopback services and synthetic data.

In one terminal, start the synthetic API.

```sh
go run ./examples/basic
```

In another terminal, build and start Stresswire.

```sh
make run
```

From a third terminal, exercise ordinary forwarding, injection, and a real upstream error.

```sh
curl -i http://127.0.0.1:8080/banking/accounts
curl -i http://127.0.0.1:8080/banking/injected-outage
curl -i http://127.0.0.1:8080/banking/provider-error
```

In the Stresswire terminal, look for a 200 with outcome `forwarded`, a synthetic 503 with outcome `injected` and fault `http_error`, and an upstream 503 with outcome `upstream_error`. Stop Stresswire with Ctrl-C to see process counters in the shutdown log. See [the full example](examples/basic/README.md) for all example faults.

For another configuration file, run `./bin/stresswire -config path/to/stresswire.yaml` after `make build`. Stresswire binds to loopback by default and is intended for authorised development and test environments.

## Develop

```sh
make build
make lint
make test
make test-race
make fuzz
make workload
make benchmark
make vuln
```

See the [configuration reference](docs/configuration.md), [engineering verification](docs/verification.md), [architecture](ARCHITECTURE.md), [security model](SECURITY.md), and [Checkpoint A report](docs/checkpoint-a-report.md). The [roadmap](ROADMAP.md) covers future checkpoints.

[Apache License 2.0](LICENSE).
