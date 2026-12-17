#!/usr/bin/env python3
"""Exercise verifier rejection paths on copies of a known-good release set."""

import json
from pathlib import Path
import sys
import tempfile
import zipfile

from verify_release import contents, filenames, identity, manifest, sha, verify_inventory


def rejects(label, fn, *args):
    try:
        fn(*args)
    except ValueError as error:
        print(f"rejected {label}: {error}")
        return
    raise RuntimeError(f"accepted {label}")


def main(folder, revision, version):
    names = filenames(revision, version)
    rows = manifest(folder, names)
    target = "linux-amd64"
    archive = folder / names[target]
    files = contents(archive, target, rows[archive.name])
    verify_inventory(files, target, revision, version)

    with tempfile.TemporaryDirectory() as work:
        root = Path(work)
        sums = root / "SHA256SUMS"
        lines = (folder / sums.name).read_bytes().splitlines(keepends=True)
        for label, bad in [("missing target", lines[1:]), ("duplicate target", lines + lines[:1]),
                           ("bad digest", [b"!" + lines[0][1:]] + lines[1:])]:
            sums.write_bytes(b"".join(bad))
            rejects(label, manifest, root, names)
        broken = root / archive.name
        broken.write_bytes(archive.read_bytes()[:-1])
        rejects("damaged archive", contents, broken, target, rows[archive.name])
        bad_zip = root / "test.zip"
        for label, entry in [("wrong root", "other/file"), ("traversal", target + "/../file"),
                             ("symlink", target + "/link")]:
            with zipfile.ZipFile(bad_zip, "w") as out:
                info = zipfile.ZipInfo(entry)
                info.external_attr = (0o120777 if label == "symlink" else 0o100644) << 16
                out.writestr(info, "bad")
            rejects(label, contents, bad_zip, target, sha(bad_zip))

    for key, bad in (("revision", "wrong"), ("version", "v999.0.0"), ("target", "darwin-amd64"),
                     ("working_tree_modified", True), ("binary_sha256", "0" * 64)):
        info = json.loads(files["BUILDINFO.json"])
        info[key] = bad
        rejects(key, identity, {**files, "BUILDINFO.json": json.dumps(info)}, target, revision, version)
    without_notice = files.copy()
    del without_notice["NOTICE"]
    rejects("missing notice", verify_inventory, without_notice, target, revision, version)
    rejects("changed licence", verify_inventory, {**files, "LICENSE": b"modified"}, target, revision, version)
    for field in ("packages", "relationships"):
        doc = json.loads(files["sbom.spdx.json"])
        doc[field].pop()
        rejects("incomplete SPDX " + field, verify_inventory,
                {**files, "sbom.spdx.json": json.dumps(doc)}, target, revision, version)


if __name__ == "__main__":
    main(Path(sys.argv[1]), sys.argv[2], sys.argv[3])
