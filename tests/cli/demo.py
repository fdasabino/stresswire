"""Check the exact native executable without a checkout or tools on its PATH."""

from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile

from recipes import check_reports


def exercise(executable, case):
    with tempfile.TemporaryDirectory(prefix="stresswire rehearsal ") as folder:
        root = Path(folder)
        env = dict(os.environ, PATH="", TMPDIR=folder, TEMP=folder, TMP=folder,
                   HTTP_PROXY="http://127.0.0.1:1", HTTPS_PROXY="http://127.0.0.1:1")
        expected = None
        for i in range(10):
            project = f"result-{i}"
            result = subprocess.run([executable, "demo", "--case", case, "--json", project + ".json",
                                     "--junit", project + ".xml"], cwd=root, env=env, encoding="utf-8",
                                    capture_output=True, timeout=40)
            assert not result.stdout
            assert "One-time code" not in result.stderr
            meaning = check_reports(case, root, project, result)
            if expected is not None:
                assert meaning == expected, "non-deterministic evidence"
            expected = meaning
            port = int(re.search(r"ready at 127\.0\.0\.1:(\d+)", result.stderr)[1])
            with socket.socket() as sock:
                sock.settimeout(1)
                assert sock.connect_ex(("127.0.0.1", port)) != 0, "orphan listener"
            for ext in (".json", ".xml"):
                (root / (project + ext)).unlink()
            assert not list(root.iterdir()), "unexpected temporary files"
        print(f"D1 {case} x10 · stable evidence, JSON/JUnit and cleanup", flush=True)


if __name__ == "__main__":
    binary = Path(sys.argv[1]).resolve(strict=True)
    with ThreadPoolExecutor(max_workers=2) as pool:
        cases = [pool.submit(exercise, binary, case) for case in ("outage", "missing-context")]
        for job in cases:
            job.result()
