#!/bin/sh
set -eu

if [ "$#" -ne 3 ]; then
  printf 'Usage: sh scripts/smoke-container.sh IMAGE linux/ARCH PREPARED_RELEASE_DIRECTORY\n' >&2
  exit 2
fi
image=$1
platform=$2
artifacts=$(cd "$3" && pwd)
arch=${platform#linux/}
case "$platform" in linux/arm64|linux/amd64) ;; *) exit 2 ;; esac
scratch=$(mktemp -d)
engine=
fixture=
cleanup() {
  if [ -n "$fixture" ]; then docker rm -f "$fixture" >/dev/null 2>&1 || true; fi
  if [ -n "$engine" ]; then docker rm -f "$engine" >/dev/null 2>&1 || true; fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT
trap 'exit 130' INT TERM
mkdir "$scratch/fixtures"
fixtures="$scratch/fixtures"
sed 's/127.0.0.1:8080/127.0.0.1:18080/' examples/resilience/bootstrap.yaml > "$fixtures/config.yaml"
cp examples/resilience/targets.yaml examples/resilience/suite.yaml "$fixtures/"
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -mod=readonly -trimpath -o "$fixtures/application" ./examples/resilience
test "$(docker image inspect --format '{{.Config.User}}' "$image")" = 65532:65532
docker run --rm --platform "$platform" --network none --read-only "$image" version --json
if docker run --rm --platform "$platform" --network none --read-only "$image" \
  start --db /state/catalog.db --management-listen 0.0.0.0:8082 >"$scratch/bind.log" 2>&1; then
  printf 'Non-loopback management binding was accepted.\n' >&2
  exit 1
fi
grep -q 'management listener must be a numeric loopback address' "$scratch/bind.log"
engine=$(docker run -d --platform "$platform" --network none --read-only --cap-drop=ALL \
  --security-opt no-new-privileges --tmpfs /state:rw,nosuid,nodev,size=16m,mode=0700,uid=65532,gid=65532 \
  --tmpfs /tmp:rw,nosuid,nodev,noexec,size=16m,mode=1777 \
  --mount "type=bind,src=$fixtures,dst=/fixtures,readonly" \
  "$image" start --db /state/catalog.db)
test "$(docker inspect --format '{{len .HostConfig.PortBindings}}' "$engine")" = 0
attempt=0
until docker exec "$engine" /usr/local/bin/stresswire status --management 127.0.0.1:8082 \
  --token-file /state/management.token --json; do
  attempt=$((attempt + 1))
  test "$attempt" -le 50 || { docker logs "$engine"; exit 1; }
  sleep 0.1
done
fixture=$(docker run -d --platform "$platform" --network "container:$engine" --read-only --cap-drop=ALL \
  --security-opt no-new-privileges --entrypoint /fixtures/application \
  --mount "type=bind,src=$fixtures,dst=/fixtures,readonly" "$image" -proxy http://127.0.0.1:18080/bank)
attempt=0
until docker logs "$fixture" 2>&1 | grep -q '^application='; do
  attempt=$((attempt + 1))
  test "$attempt" -le 50 || { docker logs "$fixture"; exit 1; }
  sleep 0.1
done
# Stream each report directly. Docker cannot copy files out of a tmpfs mount.
run_case() {
  docker exec "$engine" /usr/local/bin/stresswire test --config /fixtures/config.yaml \
    --targets /fixtures/targets.yaml --suite-file /fixtures/suite.yaml --case fallback-and-recovery "$@"
}
run_case --json - >"$scratch/report.json"
run_case --json= --junit - >"$scratch/report.xml"
python3 - "$scratch" <<'PY'
import json, pathlib, sys
from xml.etree import ElementTree
root = pathlib.Path(sys.argv[1])
run = json.loads((root / "report.json").read_text())
assert run["state"] == "passed" and run["cleanup"] == "released"
assert ElementTree.parse(root / "report.xml").getroot().get("errors") == "0"
PY
docker stop --timeout 5 "$fixture" "$engine"
test "$(docker inspect --format '{{.State.ExitCode}}' "$engine")" = 0
test "$(docker inspect --format '{{.State.ExitCode}}' "$fixture")" = 0
test -f "$artifacts/SHA256SUMS"
printf 'Container smoke passed on %s with private tmpfs state and no published ports.\n' "$platform"
