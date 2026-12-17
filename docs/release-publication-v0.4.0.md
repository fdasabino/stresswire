# Stresswire v0.4.0 Developer Preview

[Published on GitHub](https://github.com/fdasabino/stresswire/releases/tag/v0.4.0) on 17 December 2026 at 12:45:42 UTC as prerelease 486356971. [Release notes and upgrades](release-notes-v0.4.0.md) · [Installation](install.md)

## Provenance

The annotated tag `v0.4.0` (object `c4396664ed57d638bc9f202375d745ad6e810a02`) resolves to [`07bb59bbf24bd7123c69e961413388f474771938`](https://github.com/fdasabino/stresswire/commit/07bb59bbf24bd7123c69e961413388f474771938). Git and GitHub agreed on the commit. [Main CI](https://github.com/fdasabino/stresswire/actions/runs/50052926601) passed before packaging.

All six files came directly from [candidate A](https://github.com/fdasabino/stresswire/actions/runs/50053788045), artifact `17117485250`. Its workflow ZIP had SHA-256 `5e0500040ab8a035a8a217a150179650144f58248d5390f2bffedc829adf98d0`. The [independent build](https://github.com/fdasabino/stresswire/actions/runs/50053794969) reproduced all six files byte for byte. Only A was uploaded. All prior tags, four release records and 24 assets were preserved.

## Public download verification

The staged GitHub asset names, lengths and digests matched A. After publication, anonymous HTTPS downloads matched the original bytes and GitHub digests. All five archives passed the pinned manifest, build identity, SPDX inventory and licence notice checks.

| Public asset | Bytes | Asset SHA-256 | Executable SHA-256 |
| --- | ---: | --- | --- |
| [SHA256SUMS](https://github.com/fdasabino/stresswire/releases/download/v0.4.0/SHA256SUMS) | 516 | `a5c1dc6645cf8321ef6368edd49583c5f4862b6a9df394afdaeed20fe55ca337` | — |
| [stresswire-v0.4.0-darwin-amd64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.4.0/stresswire-v0.4.0-darwin-amd64.tar.gz) | 11598592 | `9717416c7b04fa0a1577dfaaf6d1beedd14faba4311b581cd9861083c67b1c94` | `489b75b45ef21244b9bbdc88e6e79063c241458788ed2ce8d048bb1015e13dee` |
| [stresswire-v0.4.0-darwin-arm64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.4.0/stresswire-v0.4.0-darwin-arm64.tar.gz) | 10985829 | `f3e478e4d779dbd72af5a3d6f16b8e6c04f68c1d0a28fce41619ec60972187ff` | `648bd9122e07274e9f34125ae6214da544d50596e9ae97700d45e37c0843bc28` |
| [stresswire-v0.4.0-linux-amd64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.4.0/stresswire-v0.4.0-linux-amd64.tar.gz) | 11556059 | `86bd74763df2b922c13029c69e2459ee75ae3218983a5bc17aac618c09fd9dfd` | `42282cf00564b3ca4d9ef02a8615b2ad91570b846057ed0cc2663ebb5950d981` |
| [stresswire-v0.4.0-linux-arm64.tar.gz](https://github.com/fdasabino/stresswire/releases/download/v0.4.0/stresswire-v0.4.0-linux-arm64.tar.gz) | 10710023 | `9fe499cb41f1d5e0ed506b78ebcf46177e0e099b68ceb0f41fcbda771aa4a620` | `c5f70e77d6129e9d8591509114fdca81ea5b1c8fa60803ac124f27fd6300371c` |
| [stresswire-v0.4.0-windows-amd64.zip](https://github.com/fdasabino/stresswire/releases/download/v0.4.0/stresswire-v0.4.0-windows-amd64.zip) | 11719413 | `0086c00f5d23e34c55768e12e8d720110753bfd0c6d3d298ae1bbc74f62e7c88` | `1ec564673801bcba36b446157759d78c6ccbf82cf7daea04509d74af4fd59b21` |

The [public installation matrix](https://github.com/fdasabino/stresswire/actions/runs/50056170973) downloaded the published archive and checksum file on macOS arm64 and amd64, Linux arm64 and amd64, and Windows amd64. Each executable matched the hash above and reported v0.4.0, Go 1.27.5, the approved revision, a clean build and the expected platform. Each ran the local demo, repeated both outcomes ten times, checked JSON and JUnit and released its listeners. The Windows job also checked private NTFS access and interactive Ctrl+C shutdown.

## Adoption workflow

The [packaged workflow](../.github/workflows/packaged-resilience.yml) used the published Linux amd64 executable and fixtures pinned to the tagged revision. The following jobs ran on [the alignment commit](https://github.com/fdasabino/stresswire/commit/fe538524cb5e8e6bb2de36e31e9d98c10b9e0b77). The negative controls intentionally failed at the final gate. Each preserved JSON and JUnit evidence before gating. Both report formats agreed with the CLI status and confirmed released cleanup.

| Case | CLI exit | Outcome | Gate |
| --- | ---: | --- | --- |
| [Outage](https://github.com/fdasabino/stresswire/actions/runs/50056265372) | 0 | Verified pass | Accepted |
| [Wrong status](https://github.com/fdasabino/stresswire/actions/runs/50056271030) | 1 | Failed | Rejected |
| [Missing context](https://github.com/fdasabino/stresswire/actions/runs/50056277353) | 3 | Inconclusive | Rejected |
| [Absent fault](https://github.com/fdasabino/stresswire/actions/runs/50056283397) | 1 | Failed | Rejected |

The [upgrade procedure](release-notes-v0.4.0.md#upgrading-from-an-earlier-preview) was rehearsed on disposable copies of v0.1.0, v0.1.1, v0.2.0 and v0.3.0 state on macOS arm64. Rollback requires an untouched backup. Opening upgraded data with an older binary has no compatibility guarantee.
