#!/usr/bin/env python3
"""Build local CGO-free release candidates with checksums, SPDX and notices."""

import argparse
from datetime import datetime, timezone
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import tarfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
TARGETS = ("darwin-arm64", "darwin-amd64", "linux-amd64", "linux-arm64", "windows-amd64")


def command(*args, env=None):
    return subprocess.check_output(args, cwd=ROOT, env=env, text=True).strip()


def license_files(source, dest):
    files = sorted(path for path in source.iterdir() if path.is_file() and
                   path.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS")))
    if not files:
        raise SystemExit(f"missing licence or notice in {source}")
    dest.mkdir(parents=True, exist_ok=True)
    for path in files:
        shutil.copyfile(path, dest / path.name)
    return [path.name for path in files]


def copy_go_notices(go_root, dest):
    license_path = go_root / "LICENSE"
    homebrew = go_root.name == "libexec" and (go_root.parent / "INSTALL_RECEIPT.json").is_file()
    if not license_path.is_file() and homebrew:
        # Homebrew moves LICENSE to the formula prefix and leaves PATENTS in GOROOT.
        license_path = go_root.parent / "LICENSE"
    if not license_path.is_file():
        raise SystemExit(f"missing Go licence: {license_path}")
    license_files(go_root, dest)
    if license_path.parent != go_root:
        shutil.copyfile(license_path, dest / "LICENSE")


def sha(path):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        while chunk := stream.read(1024 * 1024):
            digest.update(chunk)
    return digest.hexdigest()


def archive(stage, output, windows):
    paths = sorted(path for path in stage.rglob("*") if path.is_file())

    def mode(path):
        return 0o755 if path.name == "stresswire" else 0o644

    if windows:
        with zipfile.ZipFile(output, "w", compression=zipfile.ZIP_DEFLATED) as zip_out:
            for path in paths:
                info = zipfile.ZipInfo(stage.name + "/" + path.relative_to(stage).as_posix())
                info.create_system = 3
                info.external_attr = (stat.S_IFREG | mode(path)) << 16
                zip_out.writestr(info, path.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)
    else:
        with output.open("xb") as out, gzip.GzipFile(filename="", mode="wb", fileobj=out, mtime=0) as compressed:
            with tarfile.open(fileobj=compressed, mode="w") as tar:
                for path in paths:
                    info = tarfile.TarInfo(stage.name + "/" + path.relative_to(stage).as_posix())
                    data = path.read_bytes()
                    info.size, info.mode = len(data), mode(path)
                    tar.addfile(info, io.BytesIO(data))


def package(identifier, name, version, declared="NOASSERTION"):
    return {"SPDXID": identifier, "name": name, "versionInfo": version,
            "downloadLocation": "NOASSERTION", "filesAnalyzed": False,
            "licenseConcluded": "NOASSERTION", "licenseDeclared": declared,
            "copyrightText": "NOASSERTION"}


def assemble(target, root, module_cache, go_root, version, revision, modified, timestamp):
    system, arch = target.split("-")
    stage = root / target
    stage.mkdir()
    binary = stage / ("stresswire.exe" if system == "windows" else "stresswire")
    env = {**os.environ, "CGO_ENABLED": "0", "GOOS": system, "GOARCH": arch,
           "GOTOOLCHAIN": "local", "GOFLAGS": "", "GOAMD64": "v1", "GOARM64": "v8.0"}
    flags = f"-buildid= -X main.buildRevision={revision} -X main.buildModified={str(modified).lower()}"
    if version:
        flags += f" -X main.buildVersion={version}"
    command("go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", f"-ldflags={flags}",
            "-o", str(binary), "./cmd/stresswire", env=env)
    build_info = command("go", "version", "-m", str(binary))
    toolchain = build_info.splitlines()[0].split()[-1]
    metadata = {
        "revision": revision, "working_tree_modified": modified,
        "go": toolchain, "target": target, "binary_sha256": sha(binary)
    }
    if version:
        metadata["version"] = version
    (stage / "BUILDINFO.json").write_text(json.dumps(metadata, indent=2) + "\n", encoding="utf-8")
    shutil.copyfile(ROOT / "LICENSE", stage / "LICENSE")
    shutil.copyfile(ROOT / "internal/management/ui/licenses.md", stage / "BROWSER-NOTICES.md")
    if (ROOT / "NOTICE").is_file():
        shutil.copyfile(ROOT / "NOTICE", stage / "NOTICE")
    copy_go_notices(go_root, stage / "notices" / "go")
    app = package("SPDXRef-Application", "Stresswire", version or revision, "Apache-2.0")
    app["checksums"] = [{"algorithm": "SHA256", "checksumValue": sha(binary)}]
    packages = [app, package("SPDXRef-Go-stdlib", "Go standard library", toolchain, "BSD-3-Clause")]
    for line in build_info.splitlines()[1:]:
        columns = line.split()
        if not columns or columns[0] != "dep":
            continue
        _, name, version, checksum = columns
        notices = license_files(module_cache / f"{name}@{version}", stage / "notices" / "modules" / name)
        dependency = package(f"SPDXRef-Go-{len(packages)}", name, version)
        dependency["comment"] = f"Go sum {checksum}. Notices: " + ", ".join(notices)
        packages.append(dependency)
    for heading in (stage / "BROWSER-NOTICES.md").read_text(encoding="utf-8").splitlines():
        if match := re.fullmatch(r"## (.+) - (\S+) \((.+)\)", heading):
            packages.append(package(f"SPDXRef-Browser-{len(packages)}", *match.groups()))
    spdx = {
        "spdxVersion": "SPDX-2.3", "dataLicense": "CC0-1.0", "SPDXID": "SPDXRef-DOCUMENT",
        "name": f"Stresswire {target}", "documentNamespace": f"https://spdx.org/spdxdocs/stresswire-{sha(binary)}",
        "creationInfo": {"creators": ["Tool: Stresswire local release builder"], "created": timestamp},
        "packages": packages,
        "relationships": [
            {"spdxElementId": "SPDXRef-DOCUMENT", "relationshipType": "DESCRIBES", "relatedSpdxElement": app["SPDXID"]},
            *({"spdxElementId": app["SPDXID"], "relationshipType": "DEPENDS_ON",
               "relatedSpdxElement": item["SPDXID"]} for item in packages[1:]),
        ],
    }
    (stage / "sbom.spdx.json").write_text(json.dumps(spdx, indent=2) + "\n", encoding="utf-8")
    return stage


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True, help="new output directory")
    parser.add_argument("--target", choices=TARGETS, action="append", help="repeat to select specific targets")
    parser.add_argument("--version", help="version such as v0.1.0, requires a clean checkout")
    args = parser.parse_args()
    targets = args.target or TARGETS
    if len(set(targets)) != len(targets):
        parser.error("each target may be requested once")
    revision = command("git", "rev-parse", "HEAD")
    modified = bool(command("git", "status", "--porcelain", "--untracked-files=all"))
    if args.version is not None:
        if not re.fullmatch(r"v(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}", args.version):
            parser.error("--version must use the form vMAJOR.MINOR.PATCH")
        if modified:
            parser.error("--version requires a clean checkout")
    archive_version = args.version or (revision[:12] + ("-local" if modified else ""))
    timestamp = command("git", "show", "-s", "--format=%cI", revision)
    timestamp = datetime.fromisoformat(timestamp).astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    root = args.out.resolve()
    root.mkdir(parents=True)
    module_cache = Path(command("go", "env", "GOMODCACHE"))
    go_root = Path(command("go", "env", "GOROOT"))
    archives = []
    for target in targets:
        stage = assemble(target, root, module_cache, go_root, args.version, revision, modified, timestamp)
        windows = target.startswith("windows")
        artifact = root / f"stresswire-{archive_version}-{target}{'.zip' if windows else '.tar.gz'}"
        archive(stage, artifact, windows)
        archives.append(artifact)
        print(artifact.name, flush=True)
    (root / "SHA256SUMS").write_text("".join(f"{sha(item)}  {item.name}\n" for item in archives), encoding="utf-8")


if __name__ == "__main__":
    main()
