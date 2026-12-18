#!/bin/sh
# Run from the repository root on an already reserved host. No pulls or remote jobs.
set -eu
umask 077
mode=${1:?expected smoke, pilot, capacity, interrupt, quota or soak}
name=${2:?expected new evidence directory name}
variant=${3:-release}
case "$name" in ''|.*|*[!A-Za-z0-9_-]*) exit 2 ;; esac
case "$variant" in release|companion) ;; *) exit 2 ;; esac
: "${B2_IMAGE:?set B2_IMAGE to an existing Python image ID}"
: "${B2_CPUS:?set B2_CPUS to four reserved logical processors}"
: "${B2_BIN:?set B2_BIN to an absolute directory with the frozen executables}"
case "$B2_BIN" in /*) ;; *) exit 2 ;; esac
case "$mode" in
    smoke|headroom|pilot|soak)
        set -- tests/qualification/run.py "$mode"
        if [ "$variant" = companion ]; then set -- "$@" --companion; fi ;;
    capacity|interrupt|quota)
        test "$variant" = release
        set -- "tests/qualification/$mode.py" ;;
    *) exit 2 ;;
esac
image=$(docker image inspect "$B2_IMAGE" --format '{{.Id}}')
test "$image" = "$B2_IMAGE"
if [ "$mode" = soak ]; then
    test "$(uname -sm)" = "Linux x86_64"
    test "$(docker info --format '{{.Architecture}}')" = x86_64
    test -z "$(git status --porcelain)"
    test "$(git rev-parse HEAD)" = "$(cat "$B2_BIN/revision")"
    (cd "$B2_BIN" && sha256sum --check SHA256SUMS)
fi
evidence="$PWD/dist/b2/$name"
mkdir -p "$PWD/dist/b2"
mkdir "$evidence"
{
    uname -smr
    git rev-parse HEAD
    git status --porcelain --untracked-files=no
    docker version --format '{{.Server.Version}}'
    printf '%s\n' "$image" "$B2_CPUS" "$mode" "$variant"
    date -u
} > "$evidence/host.txt"
# An extra, bounded filesystem is used only for the quota trial.
quota=
if [ "$mode" = quota ]; then quota=--tmpfs=/quota:rw,noexec,nosuid,nodev,size=8m; fi
docker run --rm --pull=never --network none ${quota:+"$quota"} \
    --cpuset-cpus "$B2_CPUS" --cpus=4 --memory 2g --memory-swap 2g --pids-limit 256 \
    --cap-drop=ALL --security-opt=no-new-privileges \
    -v "$B2_BIN:/tools:ro" -v "$evidence:/out" -v "$PWD/tests:/work/tests:ro" \
    -v "$PWD/examples/resilience:/work/examples/resilience:ro" -w /work \
    "$image" python -Bu "$@" > "$evidence/check.log" 2>&1 || {
        tail -n 25 "$evidence/check.log" >&2
        exit 1
    }
tail -n 5 "$evidence/check.log"
case "$mode" in
    smoke|headroom|pilot|soak)
        python3 -B tests/qualification/assess.py "$evidence" > "$evidence/assessment.json" ;;
esac
