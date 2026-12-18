"""Drive the packaged demo in a native Windows console without logging credentials."""

from contextlib import ExitStack
import ctypes as c
from ctypes import wintypes as w
import msvcrt
import os
from pathlib import Path
import re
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


def descriptor(path):
    # Read the kernel DACL, including inherited ACEs on open SQLite files.
    security = c.WinDLL("advapi32", use_last_error=True)
    sd = c.c_void_p()
    text = w.LPWSTR()
    file_object, owner_and_dacl = 1, 0x01 | 0x04
    error = security.GetNamedSecurityInfoW(str(path), file_object, owner_and_dacl, None, None, None, None, c.byref(sd))
    if error:
        raise c.WinError(error)
    try:
        check(security.ConvertSecurityDescriptorToStringSecurityDescriptorW(sd, 1, owner_and_dacl, c.byref(text), None))
        return text.value
    finally:
        kernel.LocalFree(text)
        kernel.LocalFree(sd)


def inspect_private_files(state, sid):
    files = list(state.iterdir())
    # SDDL aliases include SYSTEM, built-in administrators and local Administrator.
    # OW (Owner Rights) is safe only when the object's owner is trusted too.
    trusted = {"operator", "SY", "BA", "LA"}
    for path in [state, *files]:
        acl = descriptor(path).replace(sid, "operator")
        owner, sep, dacl = acl.partition("D:")
        assert sep and owner.startswith("O:") and owner[2:] in trusted, "unexpected owner"
        entries = re.findall(r"[(]([^)]+)[)]", dacl)
        assert entries, "missing or null DACL"
        grants = set()
        for entry in entries:
            kind, flags, access, _, _, principal = entry.split(";")
            assert kind == "A" and principal in trusted | {"OW"}, "unexpected NTFS grant"
            if "IO" not in flags and access == "FA":
                grants.add(principal)
        assert grants, "missing effective grant"
        label = "directory" if path == state else path.name
        print("NTFS", state.name, label, "owner", owner[2:], "grants", sorted(grants), flush=True)


def inspect_state(root, sid):
    state, = root.glob("stresswire-demo-*")
    files = list(state.iterdir())
    # Exclusive SQLite locking may keep the SHM index in memory.
    names = {path.name for path in files}
    assert {"demo.db", "demo.db-wal", "management.token"} <= names, names
    inspect_private_files(state, sid)
    # Verify operator read access without sending the credential to the test log.
    assert len((state / "management.token").read_bytes().strip()) == 64


def inspect_tcp(pid):
    raw = subprocess.check_output(["netstat.exe", "-ano", "-p", "tcp"], timeout=15,
                                  stdin=subprocess.DEVNULL, stderr=subprocess.PIPE,
                                  creationflags=subprocess.CREATE_NO_WINDOW)
    ports = []
    for line in raw.decode("ascii", "replace").splitlines():
        fields = line.split()
        if len(fields) != 5 or fields[0] != "TCP" or fields[-1] != str(pid):
            continue
        _, local, remote, state, _ = fields
        if state == "LISTENING":
            assert local.startswith("127.0.0.1:"), local
            ports.append(int(local.split(":")[1]))
        elif state == "ESTABLISHED":
            assert remote.startswith("127.0.0.1:"), remote
    assert len(set(ports)) == 4, ports
    print("D1 four loopback listeners and no external established connections at inspection", flush=True)
    return ports


def private_root(root):
    filesystem = c.create_unicode_buffer(32)
    check(kernel.GetVolumeInformationW(root.anchor, None, 0, None, None, None, filesystem, len(filesystem)))
    assert filesystem.value == "NTFS", filesystem.value

    # A private, inheritable operator grant models the documented NTFS prerequisite.
    sid = subprocess.check_output(["pwsh", "-NoProfile", "-Command",
                                   "[Security.Principal.WindowsIdentity]::GetCurrent().User.Value"],
                                  text=True, timeout=20).strip()
    subprocess.run(["icacls", root, "/inheritance:r", "/grant:r", f"*{sid}:(OI)(CI)F"],
                   stdout=subprocess.DEVNULL, check=True, timeout=20)
    return sid


def exercise(binary, root):
    sid = private_root(root)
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
                ports = inspect_tcp(proc.pid)
                try:
                    inspect_state(root, sid)
                except (AssertionError, OSError, ValueError) as error:
                    # Still exercise Ctrl+C and cleanup if permission inspection fails.
                    inspection_error = error
                else:
                    inspection_error = None
                processes = (w.DWORD * 8)()
                count = kernel.GetConsoleProcessList(processes, len(processes))
                assert count == 2 and set(processes[:count]) == {os.getpid(), proc.pid}, (count, list(processes))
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
    if inspection_error is not None:
        raise inspection_error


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
