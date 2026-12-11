# Local release readiness

Checkpoint F prepares local archives, an image definition and a hosted verification plan. Public distribution is a separate decision.

| Gate | State |
| --- | --- |
| Recoverable baseline | Checkpoint E commit `852ea35` is tagged `checkpoint-e`. Work is on `feature/checkpoint-f`. |
| Verification | See the [final checkpoint evidence](checkpoint-f-report.md). The hosted verification evidence is tracked separately from the local checkpoint verification. |
| Candidate archives | The [distribution procedure](distribution.md) builds five CGO-free archives with checksums, SPDX and notices. Only macOS arm64 runtime is verified locally. |
| Docker | A minimal non-root image definition and smoke procedure are prepared. The local Docker daemon was unavailable during the first verification run. |
| Licence | The operator confirmed Apache 2.0 for the private source repository. The licence is included in candidate archives. Public distribution remains a separate release decision. |
| Accessibility and browser support | See [accessibility review](accessibility-review.md) and [platform matrix](platform-compatibility.md) for verified scope and remaining manual checks. |

## Distributed components and attribution

| Area | Inventory and evidence |
| --- | --- |
| Go runtime and standard library | Go 1.27.5, BSD-3-Clause and applicable Go notices and patent text. Copied from the selected toolchain. |
| Linked Go modules | `github.com/dustin/go-humanize` (MIT), `github.com/google/uuid` (BSD-3-Clause), `github.com/mattn/go-isatty` (MIT), `github.com/ncruces/go-strftime` (MIT), `github.com/remyoudompheng/bigfft` (BSD-3-Clause), `go.yaml.in/yaml/v3` (mixed MIT/Apache-2.0), `golang.org/x/sys` (BSD-3-Clause), and `modernc.org/libc`, `mathutil`, `memory` and `sqlite` (BSD-family module licences with additional notices where applicable). SQLite includes public-domain source and separately attributed components. The packaging script reads the compiled binary’s linked module versions and copies their licence and notice files. |
| Embedded console | React 19.3.1, React DOM 19.3.1 and Scheduler 0.28.0 (MIT). IBM Plex Mono and Sans 5.3.0 (OFL-1.1). Vite emits exact bundled versions and original licence text in the checked-in browser notices. |
| Build and verification dependencies | The Go module graph and sums are defined in `go.mod` and `go.sum`. Frontend build tooling and subdependencies are recorded in `web/package-lock.json`. Playwright and Playwright Core 1.66.0 (Apache-2.0) use a separate integrity-locked verification directory. Browser binaries, test tooling and source-only transitive Go dependencies are outside the executable SBOM. |
| Container runtime | The official distroless static Debian 13 base is supplied as a registry digest. Its package provenance and security update lifecycle are separate from the packaged executable. |

The source audit used the original licence files and generated bundled notices. The release builder uses `NOASSERTION` for Go-module licence declarations where it does not mechanically assert a single SPDX expression. Archive contents include those modules' original files. The reviewed linked and embedded licence terms can coexist with Apache 2.0 if their attribution and redistribution conditions are maintained. Final release approval covers the exact source, archives and container base digest. [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0), [OFL redistribution guidance](https://openfontlicense.org/how-to-use-ofl-fonts/)

## Before Checkpoint G publication

Verify the hosted workflows, native target environments, browser and assistive-technology limits, Docker operation, and the corresponding licence inventory. Confirm the licence, archive version, supported platforms and release notes with the operator. Build from the reviewed committed revision, regenerate checksums and SBOMs, and verify those exact archives before requesting any publication. [Distribution procedure](distribution.md)
