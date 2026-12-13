#!/usr/bin/env python3
"""Install the pinned Archify release in this checkout."""

import hashlib
import io
from pathlib import Path
import tempfile
import urllib.request
import zipfile


VERSION = "3.3.5"
RELEASE_URL = f"https://github.com/tt-a1i/archify/releases/download/v{VERSION}/archify.zip"
RELEASE_SHA256 = "9bd02384334090925b39bd08475b08853969c123bd8d120e85eefcc11c903277"
MAX_DOWNLOAD_BYTES = 8 * 1024 * 1024
CLI_PATH = Path("archify/bin/archify.mjs")


def install(root):
    destination = root / ".archify" / f"v{VERSION}"
    cli = destination / CLI_PATH
    if cli.is_file():
        return cli
    if destination.exists():
        raise ValueError(f"Incomplete installation at {destination}. Remove that directory before retrying.")

    with urllib.request.urlopen(RELEASE_URL, timeout=30) as response:
        archive_bytes = response.read(MAX_DOWNLOAD_BYTES + 1)
    if len(archive_bytes) > MAX_DOWNLOAD_BYTES:
        raise ValueError("Archify release archive exceeds the download size limit.")
    if hashlib.sha256(archive_bytes).hexdigest() != RELEASE_SHA256:
        raise ValueError("Archify release archive SHA-256 does not match the pinned checksum.")

    destination.parent.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=destination.parent) as temp_dir:
        staged = Path(temp_dir) / "release"
        with zipfile.ZipFile(io.BytesIO(archive_bytes)) as archive:
            archive.extractall(staged)
        if not (staged / CLI_PATH).is_file():
            raise ValueError("Archify release archive does not contain its CLI.")
        staged.rename(destination)
    return cli


if __name__ == "__main__":
    try:
        print(install(Path(__file__).resolve().parents[1]))
    except (OSError, ValueError, zipfile.BadZipFile) as error:
        raise SystemExit(f"Archify installation failed: {error}") from None
