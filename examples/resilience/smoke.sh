#!/bin/sh
set -eu

scratch=$(mktemp -d)
chmod 700 "$scratch"
app=
engine=
cleanup() {
  for pid in "$engine" "$app"; do
    if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" || true; fi
  done
  rm -rf "$scratch"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
GO=${GO:-go}
proxy=${STRESSWIRE_RESILIENCE_PROXY_PORT:-13880}
management=${STRESSWIRE_RESILIENCE_MANAGEMENT_PORT:-13882}
"$GO" build -o "$scratch/example" ./examples/resilience
"$scratch/example" -app-listen 127.0.0.1:0 -dependency-listen 127.0.0.1:0 -proxy "http://127.0.0.1:$proxy/bank" >"$scratch/app.log" 2>&1 &
app=$!
ready() {
  pattern=$1 file=$2 child=$3 tries=0
  until grep -q "$pattern" "$file"; do
    tries=$((tries+1))
    if [ "$tries" -gt 100 ] || ! kill -0 "$child" 2>/dev/null; then
      cat "$file" >&2
      return 1
    fi
    sleep 0.1
  done
}
ready '^application=' "$scratch/app.log" "$app"
application_url=$(sed -n 's/^application=\([^ ]*\) dependency=.*/http:\/\/\1/p' "$scratch/app.log")
bank_url=$(sed -n 's/.* dependency=\(.*\)$/http:\/\/\1/p' "$scratch/app.log")
sed -e "s/127.0.0.1:8080/127.0.0.1:$proxy/" -e "s#http://127.0.0.1:8092#$bank_url#" examples/resilience/bootstrap.yaml >"$scratch/bootstrap.yaml"
sed "s#http://127.0.0.1:8091#$application_url#" examples/resilience/targets.yaml >"$scratch/targets.yaml"
./bin/stresswire -config "$scratch/bootstrap.yaml" -db "$scratch/state.db" \
  -management-listen "127.0.0.1:$management" -test-targets "$scratch/targets.yaml" >"$scratch/engine.log" 2>&1 &
engine=$!
ready 'management listening' "$scratch/engine.log" "$engine"
base="http://127.0.0.1:$management/api/v1"
api() {
  printf 'Authorization: Bearer %s\n' "$(cat "$scratch/management.token")" | curl --noproxy '*' -fsS --max-time 5 --header @- "$@"
}
api --request POST --header 'Content-Type: application/yaml' --data-binary @examples/resilience/suite.yaml \
  --dump-header "$scratch/headers" "$base/test-definitions/import" >"$scratch/suite.json"
revision=$(awk 'tolower($1)=="etag:" {sub(/\r$/, "", $2); print $2}' "$scratch/headers")
test -n "$revision"
run_test() {
  name=$1
  state=$2
  id=$(api --request POST --header "If-Match: $revision" "$base/test-suites/account-resilience/tests/$name/run" |
    sed -n 's/^{"data":{"id":\([0-9][0-9]*\)}}$/\1/p')
  test -n "$id"
  tries=0
  until api "$base/test-runs/$id" >"$scratch/run.json" && grep -q '"cleanup":"released"' "$scratch/run.json"; do
    tries=$((tries+1))
    test "$tries" -le 80
    sleep 0.1
  done
  api "$base/test-runs/$id/report" >"$scratch/$name.json"
  head -c 310 "$scratch/$name.json" | grep -q '"state":"'"$state"'"' 
  grep -q '"type":"fault_injected","state":"passed"' "$scratch/$name.json"
  grep -q '"type":"recovered","state":"passed"' "$scratch/$name.json"
  printf '%s state=%s fault_injected=passed recovery=passed\n' "$name" "$state"
}
run_test fallback-and-recovery passed
run_test deliberately-wrong-contract failed
grep -q '"type":"status_equals","state":"failed","observed_status":200' "$scratch/deliberately-wrong-contract.json"
api "$base/config" | grep -q '"enabled":false'
curl --noproxy '*' -fsS --max-time 2 "$application_url/balance" | grep -q '"mode":"live"'
