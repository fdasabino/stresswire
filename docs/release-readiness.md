# Local release readiness

Checkpoint G1 establishes the local release candidate and records completed private hosted verification for the proposed v0.1.0 developer preview. [Checkpoint G1 report](checkpoint-g1-report.md)

| Gate | State |
| --- | --- |
| Recoverable baseline | Checkpoint F commit `df061e5` is tagged as `checkpoint-f` locally and in the private repository. G1 work is on `feature/checkpoint-g`. |
| Verification | Checkpoint F passed local verification and hosted Linux CI. G1 verified native Go and CLI checks on all five target platforms, with additional Linux CI and browser coverage. [Hosted results](checkpoint-g1-report.md#hosted-ci-results) |
| Candidate archives | The [distribution procedure](distribution.md) builds five CGO-free archives with checksums, SPDX and notices. See the [platform matrix](platform-compatibility.md) for runtime evidence. |
| Docker | The local Linux arm64 candidate passed non-root, proxy, report, loopback management, restart persistence and shutdown checks. |
| Licence and proposed version | The operator confirmed Apache 2.0 as the intended public project licence and `v0.1.0` as the proposed first developer preview. Public distribution requires separate approval. |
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

## Before public distribution

Approve the final release revision and platform support wording. Build the public artifacts from that revision, regenerate checksums and SBOMs, and verify those exact artifacts. Public tagging and distribution require separate approval. [Distribution procedure](distribution.md), [remaining verification limits](checkpoint-g1-report.md#remaining-release-blockers-and-operator-actions)
