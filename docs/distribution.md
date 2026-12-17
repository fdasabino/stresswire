# Distribution and archive verification

For a published executable follow the [installation guide](install.md). The commands here are for release maintainers in a clean checkout of the matching revision.

Build all five targets with Python 3.9 or later and the Go version declared in `go.mod`. Use a reviewed commit in a clean checkout. On the release workstation, provision frontend dependencies before checking reproducibility.

```sh
go mod download
go mod verify
(cd web && npm ci --ignore-scripts --no-audit --no-fund)
make web-verify
test -z "$(git status --porcelain --untracked-files=all)" && \
  python3 scripts/release.py --version v0.4.0 --out dist/v0.4.0
```

The builder uses `CGO_ENABLED=0`, `-mod=readonly` and `-trimpath`. It includes the checked-in reproducible web bundle. Run the frontend verification before packaging. The bootstrap process can obtain Go modules and frontend dev tooling from the pinned manifests. Node is unnecessary for running the released executable.

Versioned archives are named `stresswire-<version>-<os>-<architecture>`, with `.tar.gz` for macOS/Linux and `.zip` for Windows. `--version` requires a clean checkout and takes a version such as `v0.4.0` independently of a Git tag. Omit it for commit-named development archives. Unversioned output built from a modified tree gets a `-local` marker. `BUILDINFO.json` and `stresswire version --json` record the full revision and modified status and include the product version on a versioned build.

Each archive contains the executable, project licence and notice, embedded-browser notices, Go runtime and linked-module notices, `BUILDINFO.json` and an SPDX 2.3 JSON SBOM. Use the [native installation guide](install.md) for executable verification against the published manifest. For a complete local candidate, run `shasum -a 256 -c SHA256SUMS` or `sha256sum -c SHA256SUMS` in its archive directory and compare the results with the reviewed digests.

Archives use sorted names and fixed archive metadata. Reproduction requires identical source, Go toolchain, build configuration and compression tooling. [First-test tutorial](first-resilience-test.md), [SPDX 2.3 package fields](https://spdx.github.io/spdx-spec/v2.3.1/package-information/)

The [release platform workflow](../.github/workflows/platforms.yml) verifies candidate archives for stabilization and release branches. Its manual dispatch accepts an optional version for a candidate build. The package job shares one checksummed archive set with all five native verification jobs. Use the workflow run ID, full commit SHA and manifest to identify the reviewed artifacts.

## Candidate verification

Use the [platform workflow](../.github/workflows/platforms.yml) with the explicit version input `v0.4.0` on green main. A push build uses commit names. Verify the run's actual commit. For a downloaded bundle, first check its ZIP digest against the workflow artifact record. Keep the six files together in a fresh directory. On the clean source checkout with its verified Go modules, set `REVISION`, `MANIFEST_SHA` and `PAYLOAD` from the independent review record.

```sh
python3 -B scripts/verify_release.py "$PAYLOAD" --revision "$REVISION" \
  --version v0.4.0 --manifest-sha256 "$MANIFEST_SHA"
python3 -B scripts/test_verify_release.py "$PAYLOAD" "$REVISION" v0.4.0
```

The Python standard-library verifier checks all five archives without running their programs. It compares binary build settings, linked modules, inventory relationships and original notices against the source and build toolchain. Each native job also checks its independently supplied version, manifest digest, executable metadata and real installation. Only execute trusted packages after successful verification. See the [approval and publication sequence](release-readiness.md#publication-sequence).

## Docker

Build only from a prepared release directory. Pin the official distroless static Debian 13 non-root base by digest. The image contains the CGO-free Linux binary, system trust roots from the base image, project notices and the executable SBOM. The base image's own packages and attestations remain separate from the executable SBOM. [Official distroless image matrix](https://github.com/GoogleContainerTools/distroless/blob/main/README.md)

```sh
base=gcr.io/distroless/static-debian13:nonroot
digest=$(docker buildx imagetools inspect "$base" --format '{{json .Manifest}}' | \
  python3 -c 'import json, sys; print(json.load(sys.stdin)["digest"])')
test -n "$digest" && docker buildx build --platform linux/arm64 --load \
  --build-arg "BASE_IMAGE=$base@$digest" -f Dockerfile \
  -t stresswire-v0.3.0:local dist/v0.3.0
sh scripts/smoke-container.sh stresswire-v0.3.0:local linux/arm64 dist/v0.3.0
```

The image runs as UID/GID 65532, has no shell, and publishes no ports by default. Launch it with `--read-only --cap-drop=ALL --security-opt no-new-privileges` where practical. Managed mode requires a directory writable only by UID 65532 for SQLite and its token, such as a private bind mount or Docker volume provisioned by the operator. Use a private writable `/tmp` for standalone tests. The smoke uses temporary mounts, streams reports to the host and checks signal shutdown. G1 also verified managed state across container replacement with a private named volume. [Checkpoint G1 report](checkpoint-g1-report.md)

Keep the management listener on loopback **inside its network namespace**. A bridge-network port mapping reaches the container's network interface and does not provide direct access to an inside-loopback management listener. Operators can use `docker exec` with `stresswire status --management 127.0.0.1:8082 --token-file /state/management.token`, once the private state path is mounted and the process is ready. Access to the Docker daemon is privileged. Local host browser access to this container topology is outside the verified surface.

Use a separate trusted test network for dependencies requiring communication beyond the shared loopback namespace. If intentionally publishing the data listener, bind the *host* publication to loopback and use a direct, known test route. Keep the management port unpublished. File mode readiness is verified by requesting a configured proxy route because it does not start the management API. [Docker port publishing](https://docs.docker.com/engine/network/port-publishing/), [project threat model](../SECURITY.md)
