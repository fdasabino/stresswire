# Local distribution

Build all five candidate targets with Python 3 and the Go version declared in `go.mod`.

```sh
go mod download
go mod verify
make web-verify
python3 scripts/release.py --out dist/checkpoint-f
```

The builder uses `CGO_ENABLED=0`, `-mod=readonly` and `-trimpath`. It includes the checked-in reproducible web bundle. Run the frontend verification before packaging. The bootstrap process can obtain Go modules and frontend dev tooling from the pinned manifests. Node is unnecessary for running the released executable.

Archives are named `stresswire-<commit>-<platform>-<architecture>` with `.tar.gz` for macOS/Linux and `.zip` for Windows. Uncommitted candidate builds get a `-local` marker. The archive and the CLI build metadata record the actual base revision and whether the working tree is modified. For tagged release builds from Checkpoint G onwards, choose a public version after approving the intended licence and platform matrix. A local candidate with a modified tree does not identify a unique source revision. Store the archive checksum when comparing candidates.

Each archive has the executable, project licence, embedded-browser notices, Go standard library and linked-module notices, build information and an SPDX 2.3 JSON SBOM. `SHA256SUMS` covers the five archives. Verify the checksum before extracting, then run `stresswire version --json` and the [first test](first-resilience-test.md). Archive contents use sorted names and fixed archive metadata. Binary reproducibility requires identical source inputs, Go toolchain and build configuration. [SPDX 2.3 package fields](https://spdx.github.io/spdx-spec/v2.3.1/package-information/)

## Docker

Build only from a prepared release directory. Pin the official distroless static Debian 13 non-root base by digest. The image contains the CGO-free Linux binary, system trust roots from the base image, project notices and the executable SBOM. The base image's own packages and attestations remain separate from the executable SBOM. [Official distroless image matrix](https://github.com/GoogleContainerTools/distroless/blob/main/README.md)

```sh
base=gcr.io/distroless/static-debian13:nonroot
digest=$(docker buildx imagetools inspect "$base" | awk '/^Digest:/ { print $2; exit }')
test -n "$digest" && docker buildx build --platform linux/arm64 --load \
  --build-arg "BASE_IMAGE=$base@$digest" -f Dockerfile \
  -t stresswire-checkpoint-f:local dist/checkpoint-f
sh scripts/smoke-container.sh stresswire-checkpoint-f:local linux/arm64 dist/checkpoint-f
```

The image runs as UID/GID 65532, has no shell, and publishes no ports by default. Launch it with `--read-only --cap-drop=ALL --security-opt no-new-privileges` where practical. Managed mode requires a directory writable only by UID 65532 for SQLite and its token, such as a private bind mount or Docker volume provisioned by the operator. Use a private writable `/tmp` for standalone tests. The smoke uses temporary mounts and checks signal shutdown.

Keep the management listener on loopback **inside its network namespace**. A bridge-network port mapping reaches the container's network interface and does not provide direct access to an inside-loopback management listener. Operators can use `docker exec` with `stresswire status --management 127.0.0.1:8082 --token-file /state/management.token`, once the private state path is mounted and the process is ready. Access to the Docker daemon is privileged. Local host browser access to this container topology is outside the verified surface.

Use a separate trusted test network for dependencies requiring communication beyond the shared loopback namespace. If intentionally publishing the data listener, bind the *host* publication to loopback and use a direct, known test route. Keep the management port unpublished. File mode readiness is verified by requesting a configured proxy route because it does not start the management API. [Docker port publishing](https://docs.docker.com/engine/network/port-publishing/), [project threat model](../SECURITY.md)
