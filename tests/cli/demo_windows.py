"""Drive the packaged demo in a native Windows console without logging credentials."""

from contextlib import ExitStack
import ctypes as c
from ctypes import wintypes as w
import json
import msvcrt
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time


kernel = c.WinDLL("kernel32", use_last_error=True)
CTRL_C_EVENT = 0


def check(ok):
    if not ok:
        raise c.WinError(c.get_last_error())


def inspect_state(pid, root):
    # Read the actual inherited DACL on every live file, including SQLite sidecars.
    script = r"""
    $ErrorActionPreference = 'Stop'
    $root = $env:DEMO_TEST_ROOT
    if ([IO.DriveInfo]::new([IO.Path]::GetPathRoot($root)).DriveFormat -ne 'NTFS') { throw 'Expected NTFS' }
    $user = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    $state = @(Get-ChildItem -LiteralPath $root -Directory -Filter 'stresswire-demo-*')
    if ($state.Count -ne 1) { throw 'Expected one temporary directory' }
    $files = @(Get-ChildItem -LiteralPath $state[0].FullName -Force)
    # SQLite's exclusive WAL mode can keep its shared-memory index in process.
    # Check every sidecar that exists without requiring a separate SHM file.
    foreach ($name in 'demo.db','demo.db-wal','management.token') {
        if ($name -notin $files.Name) { throw "Missing $name" }
    }
    foreach ($item in ($state + $files)) {
        $acl = Get-Acl -LiteralPath $item.FullName
        $rules = @($acl.GetAccessRules($true,$true,[Security.Principal.SecurityIdentifier]) |
            Where-Object { $_.AccessControlType -eq 'Allow' })
        if ($user -notin @($rules | ForEach-Object { $_.IdentityReference.Value })) { throw 'Missing operator grant' }
        foreach ($rule in $rules) {
            if ($rule.IdentityReference.Value -notin $user,'S-1-5-18','S-1-5-32-544') { throw 'Unexpected NTFS grant' }
        }
    }
    $tcp = @(Get-NetTCPConnection -OwningProcess $env:DEMO_TEST_PID)
    $listeners = @($tcp | Where-Object State -eq 'Listen')
    if ($listeners.Count -ne 4 -or @($listeners | Where-Object LocalAddress -ne '127.0.0.1').Count) {
        throw 'Expected four IPv4 loopback listeners'
    }
    if (@($tcp | Where-Object { $_.State -eq 'Established' -and $_.RemoteAddress -ne '127.0.0.1' }).Count) {
        throw 'Unexpected external connection'
    }
    ConvertTo-Json -InputObject @($listeners.LocalPort) -Compress
    """
    raw = subprocess.check_output(["pwsh", "-NoProfile", "-NonInteractive", "-Command", script],
                                  env=dict(os.environ, DEMO_TEST_ROOT=str(root), DEMO_TEST_PID=str(pid)),
                                  text=True, timeout=40)
    print("D1 NTFS grants restricted on state directory, SQLite DB, WAL, all present sidecars and management.token", flush=True)
    return json.loads(raw)


def exercise(binary, root):
    # A private, inheritable operator grant models the documented NTFS prerequisite.
    sid = subprocess.check_output(["pwsh", "-NoProfile", "-Command",
                                   "[Security.Principal.WindowsIdentity]::GetCurrent().User.Value"],
                                  text=True, timeout=20).strip()
    subprocess.run(["icacls", root, "/inheritance:r", "/grant:r", f"*{sid}:(OI)(CI)F"],
                   stdout=subprocess.DEVNULL, check=True, timeout=20)
    # Never broadcast a control event to the CI agent. Allocate a console
    # exclusively for this driver and the demo, with real device handles.
    kernel.FreeConsole()
    check(kernel.AllocConsole())
    try:
        # Clear any inherited ignore flag. The driver's handler is process-local.
        check(kernel.SetConsoleCtrlHandler(None, False))

        @c.WINFUNCTYPE(w.BOOL, w.DWORD)
        def handle(event):
            return event == CTRL_C_EVENT

        check(kernel.SetConsoleCtrlHandler(handle, True))
        with ExitStack() as devices:
            keyboard = os.open("CONIN$", os.O_RDONLY | os.O_BINARY)
            devices.callback(os.close, keyboard)
            screen = os.open("CONOUT$", os.O_RDWR | os.O_BINARY)
            devices.callback(os.close, screen)
            proc = subprocess.Popen([binary, "demo", "--console"], cwd=root,
                                    stdin=keyboard, stdout=screen, stderr=screen,
                                    env=dict(os.environ, TEMP=str(root), TMP=str(root), PATH=""))
            try:
                output = w.HANDLE(msvcrt.get_osfhandle(screen))
                wait_for_prompt(proc, output)
                ports = inspect_state(proc.pid, root)
                processes = (w.DWORD * 8)()
                count = kernel.GetConsoleProcessList(processes, len(processes))
                assert count == 2 and set(processes[:count]) == {os.getpid(), proc.pid}
                check(kernel.GenerateConsoleCtrlEvent(CTRL_C_EVENT, 0))
                code = proc.wait(timeout=15)
                assert code == 130, f"unexpected Ctrl+C exit {code}"
                assert not list(root.iterdir()), "private state survived Ctrl+C"
                for port in ports:
                    with socket.socket() as sock:
                        sock.settimeout(1)
                        assert sock.connect_ex(("127.0.0.1", port)) != 0, "listener survived shutdown"
            finally:
                if proc.poll() is None:
                    proc.kill()
                    proc.wait(timeout=5)
    finally:
        kernel.FreeConsole()
    print("D1 Windows interactive CTRL_C_EVENT exit 130, four listeners released and private state removed")


def wait_for_prompt(proc, output):
    # Check the screen buffer directly. Never copy a credential to the test log.
    text = c.create_unicode_buffer(8192)
    read = w.DWORD()
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        assert proc.poll() is None, f"demo ended early: {proc.returncode}"
        check(kernel.ReadConsoleOutputCharacterW(output, text, len(text), 0, c.byref(read)))
        compact = "".join(text[:read.value].split())
        if "One-timecode" in compact and "OpenRunhistory" in compact:
            return
        time.sleep(0.1)
    raise TimeoutError("interactive login did not become ready")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="demo private ") as folder:
        exercise(Path(sys.argv[1]).resolve(strict=True), Path(folder))
