"""Drive the packaged demo in a native Windows pseudoconsole without logging credentials."""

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
import threading


class StartupInfoEx(c.Structure):
    _fields_ = [("cb", w.DWORD), ("reserved", w.LPWSTR), ("desktop", w.LPWSTR),
                ("title", w.LPWSTR), ("settings", w.DWORD * 8), ("show", w.WORD),
                ("reserved_size", w.WORD), ("reserved_bytes", c.c_void_p),
                ("stdin", w.HANDLE), ("stdout", w.HANDLE), ("stderr", w.HANDLE),
                ("attributes", c.c_void_p)]


class ProcessInfo(c.Structure):
    _fields_ = [("process", w.HANDLE), ("thread", w.HANDLE), ("pid", w.DWORD), ("tid", w.DWORD)]


kernel = c.WinDLL("kernel32", use_last_error=True)
PSEUDOCONSOLE = 0x00020016
CREATE_UNICODE_ENVIRONMENT = 0x400
EXTENDED_STARTUPINFO_PRESENT = 0x00080000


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
    read_in, write_in = os.pipe()
    read_out, write_out = os.pipe()
    console = w.HANDLE()
    # COORD is two packed 16-bit integers. ConPTY owns the console handles after creation.
    hr = kernel.CreatePseudoConsole(200 | (40 << 16), w.HANDLE(msvcrt.get_osfhandle(read_in)),
                                    w.HANDLE(msvcrt.get_osfhandle(write_out)), 0, c.byref(console))
    if hr:
        raise OSError(f"CreatePseudoConsole failed: {hr:#x}")
    os.close(read_in)
    os.close(write_out)
    ready = threading.Event()

    def drain():
        pending = b""
        with os.fdopen(read_out, "rb", buffering=0) as reader:
            while chunk := reader.read(4096):
                pending = (pending + chunk)[-8192:]
                if b"One-time code" in pending and b"Open Run history" in pending:
                    ready.set()

    reader = threading.Thread(target=drain, daemon=True)
    reader.start()
    info, proc = StartupInfoEx(), ProcessInfo()
    info.cb = c.sizeof(info)
    size = c.c_size_t()
    kernel.InitializeProcThreadAttributeList(None, 1, 0, c.byref(size))
    attributes = c.create_string_buffer(size.value)
    check(kernel.InitializeProcThreadAttributeList(attributes, 1, 0, c.byref(size)))
    try:
        check(kernel.UpdateProcThreadAttribute(attributes, 0, PSEUDOCONSOLE, console,
                                               c.c_size_t(c.sizeof(console)), None, None))
        info.attributes = c.addressof(attributes)
        command = c.create_unicode_buffer(subprocess.list2cmdline([str(binary), "demo", "--console"]))
        env = dict(os.environ, TEMP=str(root), TMP=str(root), PATH="")
        block = c.create_unicode_buffer("".join(f"{k}={v}\0" for k, v in sorted(env.items(), key=lambda x: x[0].upper())) + "\0")
        check(kernel.CreateProcessW(str(binary), command, None, None, False,
                                    EXTENDED_STARTUPINFO_PRESENT | CREATE_UNICODE_ENVIRONMENT,
                                    block, str(root), c.byref(info), c.byref(proc)))
        try:
            assert ready.wait(30), "interactive login did not become ready"
            ports = inspect_state(proc.pid, root)
            # Send the Ctrl+C input byte to the console host, never terminate to simulate success.
            os.write(write_in, b"\x03")
            assert kernel.WaitForSingleObject(w.HANDLE(proc.process), 15000) == 0, "Ctrl+C shutdown timeout"
            status = w.DWORD()
            check(kernel.GetExitCodeProcess(w.HANDLE(proc.process), c.byref(status)))
            assert status.value == 130, f"unexpected Ctrl+C exit {status.value}"
            assert not list(root.iterdir()), "private state survived Ctrl+C"
            for port in ports:
                with socket.socket() as sock:
                    sock.settimeout(1)
                    assert sock.connect_ex(("127.0.0.1", port)) != 0, "listener survived shutdown"
            print("D1 Windows ConPTY Ctrl+C exit 130, all four listeners released and private state removed")
        finally:
            handle = w.HANDLE(proc.process)
            if kernel.WaitForSingleObject(handle, 0) == 258:
                kernel.TerminateProcess(handle, 1)
                kernel.WaitForSingleObject(handle, 5000)
            kernel.CloseHandle(handle)
            kernel.CloseHandle(w.HANDLE(proc.thread))
    finally:
        kernel.DeleteProcThreadAttributeList(attributes)
        kernel.ClosePseudoConsole(console)
        os.close(write_in)
        reader.join(timeout=5)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="demo private ") as folder:
        exercise(Path(sys.argv[1]).resolve(strict=True), Path(folder))
