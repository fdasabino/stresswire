# Install Stresswire

The [v0.3.0 Developer Preview](https://github.com/fdasabino/stresswire/releases/tag/v0.3.0) includes the proxy, standalone test runner and web console. No language runtime is required for the executable. **`stresswire demo` is unreleased.** Use the [verified banking test](first-resilience-test.md) with v0.3.0, or [build D1](#build-the-unreleased-demo) to try the self-contained experiment.

## v0.4.0 candidate access

The [v0.4.0 preview notes](release-notes-v0.4.0.md) describe the candidate. The public links and pins below still identify v0.3.0. Reviewers with the approved candidate files must use the separate candidate manifest digest, source revision and archive names from the review record. Never use a v0.3.0 digest for a v0.4.0 archive. [Candidate verification](distribution.md#candidate-verification)

## Choose a native archive

Download [SHA256SUMS](https://github.com/fdasabino/stresswire/releases/download/v0.3.0/SHA256SUMS) and one archive into a fresh private directory. Use `uname -sm` on macOS or Linux to identify your machine.

| System | Target | v0.3.0 archive |
| --- | --- | --- |
| macOS Apple silicon | darwin-arm64 | [tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.3.0/stresswire-v0.3.0-darwin-arm64.tar.gz) |
| macOS Intel | darwin-amd64 | [tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.3.0/stresswire-v0.3.0-darwin-amd64.tar.gz) |
| Linux x86_64 | linux-amd64 | [tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.3.0/stresswire-v0.3.0-linux-amd64.tar.gz) |
| Linux aarch64 | linux-arm64 | [tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.3.0/stresswire-v0.3.0-linux-arm64.tar.gz) |
| Windows x64 | windows-amd64 | [zip](https://github.com/fdasabino/stresswire/releases/download/v0.3.0/stresswire-v0.3.0-windows-amd64.zip) |

## Verify before extraction

Run the block for your system in the download directory. It verifies the pinned manifest and the selected archive. Stop on any error or mismatch. Keep this terminal open for the next step.

### macOS and Linux

```sh
case "$(uname -sm)" in
  "Darwin arm64") target=darwin-arm64 ;;
  "Darwin x86_64") target=darwin-amd64 ;;
  "Linux x86_64") target=linux-amd64 ;;
  "Linux aarch64") target=linux-arm64 ;;
  *) echo "Unsupported platform" >&2; target= ;;
esac
archive="stresswire-v0.3.0-$target.tar.gz"
manifest=3a0ece377ab388f78ec4a56118ee060934380dd4d5e46f596a23db71f65360ed
verify_sha() {
  if [ "$(uname -s)" = Darwin ]; then shasum -a 256 -c -
  else sha256sum -c -
  fi
}
test -n "$target" &&
  printf '%s  SHA256SUMS\n' "$manifest" | verify_sha &&
  awk -v file="$archive" '$2 == file' SHA256SUMS | verify_sha &&
  tar -xzf "$archive" &&
  export STRESSWIRE_BINARY="$PWD/$target/stresswire" &&
  "$STRESSWIRE_BINARY" version --json
```

### Windows PowerShell

```powershell
$archive = 'stresswire-v0.3.0-windows-amd64.zip'
$manifest = '3a0ece377ab388f78ec4a56118ee060934380dd4d5e46f596a23db71f65360ed'
if ((Get-FileHash SHA256SUMS -Algorithm SHA256).Hash -ne $manifest) { throw 'Bad manifest' }
$hash = (Get-FileHash $archive -Algorithm SHA256).Hash
if ((Get-Content SHA256SUMS) -notcontains "$hash  $archive") { throw 'Bad archive' }
Expand-Archive -LiteralPath $archive -DestinationPath . -ErrorAction Stop
$env:STRESSWIRE_BINARY = (Resolve-Path .\windows-amd64\stresswire.exe).Path
& $env:STRESSWIRE_BINARY version --json
```

Confirm `version` is `v0.3.0`, `revision` is `6369dd5b78d23cf2ef955545fac11450accb8ab0`, `modified` is false and the platform matches your target (for example `linux/amd64`). The commands set an absolute path for this shell. In another terminal, set it again or use the full executable path.

**Next** — [Run the first experiment](first-resilience-test.md), [connect your application](integration-recipes.md) or [start a managed console](browser-integration.md). See [platform evidence](platform-compatibility.md) and [packaging details](distribution.md).

## Build the unreleased demo

Use a source checkout containing D1 (merged in `3ff6fab`) and Go 1.27.5. From its root, run `go build -mod=readonly -trimpath -o bin/stresswire ./cmd/stresswire` and `./bin/stresswire help demo`. In PowerShell use `bin/stresswire.exe` and `.\bin\stresswire.exe help demo`. The build can download Go modules. The bundled experiment runs locally once built.

From the same directory, run `./bin/stresswire demo`. Expect live 42, cached 40 during HTTP 503, live 42 again and exit 0. [Try the inconclusive control or open the temporary console](cli.md#local-demo).
