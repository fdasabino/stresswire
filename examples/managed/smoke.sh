#!/bin/sh
set -eu

scratch=$(mktemp -d)
proxy_pid=
upstream_pid=
cleanup() {
    result=$?
    trap - EXIT
    if [ -n "$proxy_pid" ]; then
        kill "$proxy_pid" 2>/dev/null || true
        wait "$proxy_pid" 2>/dev/null || true
    fi
    if [ -n "$upstream_pid" ]; then
        kill "$upstream_pid" 2>/dev/null || true
        wait "$upstream_pid" 2>/dev/null || true
    fi
    if [ "$result" -ne 0 ]; then
        for log in "$scratch/upstream.log" "$scratch/proxy.log"; do
            if [ -f "$log" ]; then cat "$log" >&2; fi
        done
    fi
    rm -rf "$scratch"
    exit "$result"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

proxy=http://127.0.0.1:8080
bank=http://127.0.0.1:8081
management=http://127.0.0.1:8082/api/v1
token_file="$scratch/management.token"
"${GO:-go}" build -o "$scratch/bank" ./examples/basic
"$scratch/bank" >"$scratch/upstream.log" 2>&1 &
upstream_pid=$!

local_curl() {
    curl --noproxy '*' --connect-timeout 1 --max-time 3 --silent --show-error "$@"
}

api() {
    # Give curl the header through stdin so the token stays out of argv.
    printf 'Authorization: Bearer %s\n' "$(cat "$token_file")" |
        local_curl --fail --header @- "$@"
}

start_proxy() {
    ./bin/stresswire -config examples/managed/bootstrap.yaml -db "$scratch/state.db" >"$scratch/proxy.log" 2>&1 &
    proxy_pid=$!
    attempts=0
    until [ -r "$token_file" ] && api "$management/health" >/dev/null 2>&1; do
        kill -0 "$proxy_pid"
        attempts=$((attempts+1))
        if [ "$attempts" -ge 60 ]; then return 1; fi
        sleep 0.1
    done
}

proxy_status() {
    local_curl --output /dev/null --write-out '%{http_code}' "$proxy/banking/$1"
}

attempts=0
until local_curl --fail "$bank/accounts" >/dev/null 2>&1; do
    kill -0 "$upstream_pid"
    attempts=$((attempts+1))
    if [ "$attempts" -ge 60 ]; then exit 1; fi
    sleep 0.1
done
start_proxy
test "$(local_curl --output /dev/null --write-out '%{http_code}' "$management/health")" = 401
api --dump-header "$scratch/headers" "$management/services" | grep -q '"name":"banking-api"'
revision=$(awk 'tolower($1)=="etag:" {sub(/\r$/, "", $2); print $2}' "$scratch/headers")
test "$revision" = '"rev-1"'

scenario='{"name":"accounts-outage","service":"banking-api","rules":[{"match":{"method":"GET","path":"/accounts"},"fault":{"type":"http_error","status":503}}]}'
api --header "If-Match: $revision" --header 'Content-Type: application/json' --data-binary "$scenario" "$management/scenarios" >"$scratch/create.json"
test "$(proxy_status accounts)" = 200
api --request POST --header 'If-Match: "rev-2"' "$management/scenarios/accounts-outage/activate" >"$scratch/activate.json"
test "$(proxy_status accounts)" = 503
test "$(proxy_status provider-error)" = 503
api "$management/metrics" >"$scratch/metrics.json"
grep -q '"total_requests":3,"forwarded_requests":2,"injected_faults":1,"upstream_errors":1,"cancelled_requests":0' "$scratch/metrics.json"
api "$management/events" >"$scratch/events.json"
grep -q '"fault":"http_error","outcome":"injected"' "$scratch/events.json"
grep -q '"outcome":"upstream_error","forwarded":true,"upstream_error":true' "$scratch/events.json"
api --request POST --header 'If-Match: "rev-3"' "$management/scenarios/accounts-outage/deactivate" >"$scratch/deactivate.json"
test "$(proxy_status accounts)" = 200

kill -TERM "$proxy_pid"
wait "$proxy_pid"
proxy_pid=
start_proxy
api "$management/status" | grep -q '"mode":"managed","revision":4'
api "$management/scenarios/accounts-outage" | grep -q '"enabled":false'
api "$management/config/revisions" | grep -q '"action":"scenario_deactivated"'
test "$(proxy_status accounts)" = 200

api --request POST --header 'If-Match: "rev-4"' "$management/scenarios/accounts-outage/activate" >"$scratch/re-activate.json"
kill -KILL "$proxy_pid"
if wait "$proxy_pid" 2>/dev/null; then exit 1; fi
proxy_pid=
start_proxy
api "$management/status" | grep -q '"mode":"managed","revision":5'
api "$management/scenarios/accounts-outage" | grep -q '"enabled":true'
test "$(proxy_status accounts)" = 503

printf '%s\n' 'Managed smoke passed: 401 without auth, 200 before activation, injected 503, genuine 503, 200 after deactivation, persisted revision 4 after graceful restart, recovered active revision 5 after forced termination.'
cat "$scratch/metrics.json"
printf '\n'
