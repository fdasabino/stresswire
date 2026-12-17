#!/usr/bin/env python3
"""Verify Stresswire's release payload without executing any of its programs."""

import argparse
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import re
import stat
import tarfile
import tempfile
import zipfile

from release import ROOT, TARGETS, command, sha


def require(condition, message):
    if not condition:
        raise ValueError(message)


def filenames(revision, version):
    require(re.fullmatch(r"[0-9a-f]{40}", revision), "expected a full source SHA")
    label = version or revision[:12]
    if version:
        require(re.fullmatch(r"v(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*)){2}", version), "invalid version")
    return {target: f"stresswire-{label}-{target}." + ("zip" if target.startswith("windows-") else "tar.gz")
            for target in TARGETS}


def manifest(folder, names, expected_sha=None):
    path = folder / "SHA256SUMS"
    require(path.is_file() and not path.is_symlink() and path.stat().st_size <= 4096, "invalid manifest")
    raw = path.read_bytes()
    if expected_sha is not None:
        require(hashlib.sha256(raw).hexdigest() == expected_sha, "manifest checksum mismatch")
    rows = {}
    for line in raw.decode("ascii").splitlines():
        digest, separator, name = line.partition("  ")
        require(separator and re.fullmatch("[0-9a-f]{64}", digest), "malformed checksum")
        require(name not in rows, f"duplicate checksum: {name}")
        rows[name] = digest
    require(set(rows) == set(names.values()), "manifest must identify exactly the five expected targets")
    return rows


def contents(path, target, digest):
    """Read bounded ordinary files only. Never extract member names to disk."""
    require(path.is_file() and not path.is_symlink() and path.stat().st_size <= 64 << 20, "invalid archive")
    require(sha(path) == digest, f"archive checksum mismatch: {path.name}")
    files = {}
    remaining = 128 << 20

    def add(name, size, mode, regular, read):
        nonlocal remaining
        parts = name.split("/")
        require(regular and len(parts) >= 2 and parts[0] == target and
                all(re.fullmatch(r"[-a-zA-Z0-9_+.@]+", p) and p not in (".", "..") for p in parts),
                f"unsafe member: {name}")
        key = "/".join(parts[1:])
        require(key not in files and len(files) < 512, f"duplicate or excessive member: {name}")
        require(0 < size <= remaining, f"invalid member size: {name}")
        require(stat.S_IMODE(mode) == (0o755 if key == "stresswire" else 0o644), f"wrong mode: {name}")
        remaining -= size
        files[key] = read()
        require(len(files[key]) == size, f"short read: {name}")

    if path.suffix == ".zip":
        with zipfile.ZipFile(path) as archive:
            for entry in archive.infolist():
                mode = entry.external_attr >> 16
                add(entry.filename, entry.file_size, mode, stat.S_ISREG(mode), lambda: archive.read(entry))
    else:
        with tarfile.open(path, "r:gz") as archive:
            for entry in archive:
                add(entry.name, entry.size, entry.mode, entry.isfile(), lambda: archive.extractfile(entry).read())
    return files


def identity(files, target, revision, version):
    name = "stresswire.exe" if target.startswith("windows-") else "stresswire"
    binary = files[name]
    info = json.loads(files["BUILDINFO.json"])
    require(info["target"] == target and info["revision"] == revision and info["working_tree_modified"] is False,
            "wrong target, revision or dirty build")
    require(info.get("version", "") == version, "unexpected or missing version")
    require(info["binary_sha256"] == hashlib.sha256(binary).hexdigest(), "binary checksum mismatch")
    return name, info


def notice_sources(directory):
    sources = {f.name: f for f in directory.iterdir() if f.is_file() and
               f.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS"))}
    require(sources, f"no notices in {directory}")
    return sources


def verify_inventory(files, target, revision, version):
    name, info = identity(files, target, revision, version)
    with tempfile.TemporaryDirectory() as work:
        binary = Path(work) / name
        binary.write_bytes(files[name])
        lines = command("go", "version", "-m", str(binary)).splitlines()
    system, arch = target.split("-")
    toolchain = lines[0].split()[-1]
    require(toolchain == info["go"] == command("go", "env", "GOVERSION"), "unexpected Go toolchain")
    settings = {line.strip() for line in lines}
    for setting in (f"GOOS={system}", f"GOARCH={arch}", "CGO_ENABLED=0", "-trimpath=true"):
        require("build\t" + setting in settings, f"missing binary setting {setting}")

    sources = {"LICENSE": ROOT / "LICENSE", "NOTICE": ROOT / "NOTICE",
               "BROWSER-NOTICES.md": ROOT / "internal/management/ui/licenses.md"}
    goroot = Path(command("go", "env", "GOROOT"))
    notices = notice_sources(goroot)
    if "LICENSE" not in notices and goroot.name == "libexec":
        notices["LICENSE"] = goroot.parent / "LICENSE"
    require({"LICENSE", "PATENTS"} <= notices.keys(), "missing Go notices")
    sources.update({"notices/go/" + key: src for key, src in notices.items()})

    expected = {"Stresswire": (version or revision, "Apache-2.0"),
                "Go standard library": (toolchain, "BSD-3-Clause")}
    sums = set((ROOT / "go.sum").read_text().splitlines())
    cache = Path(command("go", "env", "GOMODCACHE"))
    for line in lines[1:]:
        if line.strip().startswith("dep\t"):
            _, module, dep_version, checksum = line.split()
            require(f"{module} {dep_version} {checksum}" in sums, f"unrecognized linked module {module}")
            expected[module] = (dep_version, "NOASSERTION")
            for key, src in notice_sources(cache / f"{module}@{dep_version}").items():
                sources[f"notices/modules/{module}/{key}"] = src
    modules = len(expected)
    require(modules > 2, "no linked Go modules")
    for heading in sources["BROWSER-NOTICES.md"].read_text(encoding="utf-8").splitlines():
        if heading.startswith("## "):
            match = re.fullmatch(r"## (.+) - (\S+) \((.+)\)", heading)
            require(match, "unrecognized browser notice")
            package, number, licence = match.groups()
            expected[package] = (number, licence)

    require(len(expected) > modules, "no browser packages")
    require(set(files) == sources.keys() | {name, "BUILDINFO.json", "sbom.spdx.json"},
            "unexpected archive contents or missing notices")
    for key, src in sources.items():
        require(files[key] == src.read_bytes(), f"notice mismatch: {key}")
    doc = json.loads(files["sbom.spdx.json"])
    digest = info["binary_sha256"]
    created = datetime.fromisoformat(command("git", "show", "-s", "--format=%cI", revision))
    require(doc["spdxVersion"] == "SPDX-2.3" and doc["dataLicense"] == "CC0-1.0"
            and doc["SPDXID"] == "SPDXRef-DOCUMENT" and doc["name"] == f"Stresswire {target}"
            and doc["documentNamespace"] == f"https://spdx.org/spdxdocs/stresswire-{digest}"
            and doc["creationInfo"]["creators"]
            and doc["creationInfo"]["created"] == created.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "invalid SPDX identity or creation record")
    packages = doc["packages"]
    by_id = {p["SPDXID"]: p for p in packages}
    actual = {p["name"]: (p["versionInfo"], p["licenseDeclared"]) for p in packages}
    require(len(by_id) == len(packages) == len(expected) and actual == expected and doc["SPDXID"] not in by_id,
            "duplicate, missing or incorrect SPDX package")
    app = "SPDXRef-Application"
    require(by_id[app]["name"] == "Stresswire" and
            by_id[app]["checksums"] == [{"algorithm": "SHA256", "checksumValue": digest}], "SPDX binary mismatch")
    edges = {(r["spdxElementId"], r["relationshipType"], r["relatedSpdxElement"]) for r in doc["relationships"]}
    wanted = {(app, "DEPENDS_ON", key) for key in by_id if key != app}
    wanted.add((doc["SPDXID"], "DESCRIBES", app))
    require(edges == wanted and len(doc["relationships"]) == len(wanted), "invalid SPDX relationships")
    return digest, len(packages)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path, help="directory containing only the six release files")
    parser.add_argument("--revision", required=True)
    parser.add_argument("--version", default="", help="omit for commit-named archives")
    parser.add_argument("--manifest-sha256")
    args = parser.parse_args()
    require(command("git", "rev-parse", "HEAD") == args.revision, "check out the expected revision")
    names = filenames(args.revision, args.version)
    rows = manifest(args.folder, names, args.manifest_sha256)
    require({p.name for p in args.folder.iterdir()} == set(rows) | {"SHA256SUMS"}, "unexpected release file set")
    for target, filename in names.items():
        files = contents(args.folder / filename, target, rows[filename])
        digest, count = verify_inventory(files, target, args.revision, args.version)
        print(f"{filename} archive={rows[filename]} executable={digest} packages={count}")


if __name__ == "__main__":
    main()
