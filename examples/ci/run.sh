#!/bin/sh
set -eu

if [ "$#" -lt 2 ]; then
  printf 'Usage: sh examples/ci/run.sh banking|recipes|controls|ecommerce|fintech|ai-fallback REPORT_DIRECTORY [test flags]\n' >&2
  exit 2
fi
project=$1
reports=$2
shift 2
if ! mkdir -p "$reports"; then exit 4; fi

scratch=$(mktemp -d)
fixture=
engine_pid=
cleanup() {
  if [ -n "$engine_pid" ]; then
    kill -TERM "$engine_pid" 2>/dev/null || true
    wait "$engine_pid" 2>/dev/null || true
  fi
  if [ -n "$fixture" ]; then
    kill "$fixture" 2>/dev/null || true
    wait "$fixture" 2>/dev/null || true
  fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
GO=${GO:-go}
NODE=${NODE:-node}
PYTHON=${PYTHON:-python3}
proxy=${STRESSWIRE_CI_PROXY_PORT:-13880}
case "$proxy" in ''|*[!0-9]*) exit 2 ;; esac
engine=${STRESSWIRE_BINARY:-./bin/stresswire}
config=stresswire.yaml
suite=suite.yaml
case "$project" in
  banking|recipes|controls)
    folder=examples/resilience
    config=bootstrap.yaml
    if [ "$project" != banking ]; then
      config=recipes/stresswire.yaml
      suite=recipes/$project.yaml
    fi
    "$GO" build -o "$scratch/fixture" ./examples/resilience
    "$scratch/fixture" -app-listen 127.0.0.1:0 -dependency-listen 127.0.0.1:0 \
      -proxy "http://127.0.0.1:$proxy/bank" >"$scratch/ready" 2>&1 &
    ;;
  ecommerce)
    folder=examples/ecommerce
    "$GO" build -o "$scratch/fixture" ./examples/ecommerce
    "$scratch/fixture" "http://127.0.0.1:$proxy/payments/authorize" 127.0.0.1:0 127.0.0.1:0 >"$scratch/ready" 2>&1 &
    ;;
  fintech)
    folder=examples/fintech
    "$PYTHON" "$folder/server.py" "http://127.0.0.1:$proxy/bank/ledger" 0 0 >"$scratch/ready" 2>&1 &
    ;;
  ai-fallback)
    folder=examples/ai-fallback
    "$NODE" "$folder/server.ts" "http://127.0.0.1:$proxy/provider/generate" 0 0 >"$scratch/ready" 2>&1 &
    ;;
  *) printf 'Unknown fixture %s\n' "$project" >&2; exit 2 ;;
esac
fixture=$!

attempt=0
while ! grep -Eq '^application=127\.0\.0\.1:[0-9]+ dependency=127\.0\.0\.1:[0-9]+$' "$scratch/ready"; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 100 ] || ! kill -0 "$fixture" 2>/dev/null; then
    printf 'Synthetic fixture failed to bind before the readiness deadline.\n' >&2
    exit 4
  fi
  sleep 0.1
done
app=$(sed -n 's/^application=\([^ ]*\) dependency=.*/\1/p' "$scratch/ready")
dependency=$(sed -n 's/^application=.* dependency=\(.*\)$/\1/p' "$scratch/ready")
sed -e "s/127.0.0.1:8080/127.0.0.1:$proxy/" -e "s/127.0.0.1:8092/$dependency/" \
  "$folder/$config" >"$scratch/stresswire.yaml"
sed "s/127.0.0.1:8091/$app/" "$folder/targets.yaml" >"$scratch/targets.yaml"

"$engine" test --config "$scratch/stresswire.yaml" --targets "$scratch/targets.yaml" \
  --suite-file "$folder/$suite" --json "$reports/$project.json" --junit "$reports/$project.xml" "$@" &
engine_pid=$!
code=0
wait "$engine_pid" || code=$?
engine_pid=
exit "$code"
