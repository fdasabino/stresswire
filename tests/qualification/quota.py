"""Exhaust only the private, explicitly sized /quota tmpfs in a disposable container."""
from pathlib import Path
import os
import tempfile

from fixture import check_database, check_network
from interrupt import CONFIG, SUITE, TARGETS, process


def check():
    if not __debug__:
        raise RuntimeError("Python checks required")
    os.umask(0o077)
    check_network()
    mount = Path("/quota")
    row, = (line for line in Path("/proc/self/mountinfo").read_text().splitlines()
            if line.split()[4] == str(mount))
    assert " - tmpfs " in row and not any(mount.iterdir())
    fs = os.statvfs(mount)
    assert fs.f_blocks * fs.f_frsize == 8 * 1024**2
    with tempfile.TemporaryDirectory() as work, tempfile.TemporaryDirectory(dir=mount) as db:
        state, root = Path(db), Path(work)
        (root / "config").write_text(CONFIG)
        (root / "targets").write_text(TARGETS)
        with process(root, state) as (service, _):
            service.api("/test-definitions/import", SUITE.replace("TIMEOUT", "1s").encode(), 201)
            assert service.edit(1) == 2
            before = service.api("/config")
            suite = service.api("/test-suites/interrupt")
            with tempfile.TemporaryFile(dir=mount) as ballast:
                free = os.statvfs(mount).f_bavail * fs.f_frsize
                assert 0 < free <= 8 * 1024**2
                os.posix_fallocate(ballast.fileno(), 0, free)
                assert os.statvfs(mount).f_bavail == 0
                service.api("/scenarios/unrelated/deactivate", b"", 503, '"rev-2"')
                assert service.api("/config") == before
                print("PASS quota refusal at revision 2, WAL bytes", (state / "catalog.db-wal").stat().st_size)
        check_database(state)
        with process(root, state) as (service, _):
            assert service.api("/status")["revision"] == 2 and service.api("/config") == before
            assert service.api("/test-suites/interrupt") == suite
            assert service.edit(2) == 3
        check_database(state)
    assert not any(mount.iterdir())
    print("PASS original revision, unchanged suite, successful subsequent write and quota cleanup")


if __name__ == "__main__":
    check()
