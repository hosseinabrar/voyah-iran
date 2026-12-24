#!/usr/bin/env python3
from pathlib import Path
import hashlib
import os
import subprocess
import sys
import tempfile
import zipfile

BOX = Path(__file__).resolve().parent / "TBox-antenna"


def publish():
    files = ["README.txt", "APACHE-2.0.txt", "APN-NOTICE.txt", "host_mac.sh", "host_win.ps1",
             "manage-antenna.command", "manage-antenna.cmd", "tools/SOURCES.json",
             "tools/macos/adb", "tools/macos/NOTICE.txt", "payload/SHA256SUMS"]
    files.extend("tools/windows/" + name for name in
                 ("adb.exe", "AdbWinApi.dll", "AdbWinUsbApi.dll", "libwinpthread-1.dll", "NOTICE.txt"))
    for line in (BOX / "payload/SHA256SUMS").read_text().splitlines():
        digest, name = line.split()
        if Path(name).name != name or hashlib.sha256((BOX/"payload"/name).read_bytes()).hexdigest() != digest:
            sys.exit("Invalid antenna payload: " + name)
        files.append("payload/" + name)
    files.extend(["detect.sh", "radio-c/apply.sh", "radio-c/SHA256SUMS"])
    for entry in (BOX / "radio-c/SHA256SUMS").read_text().splitlines():
        digest, name = entry.split()
        if name not in ("md1dsp.img", "md1img.img") or hashlib.sha256((BOX/"radio-c"/name).read_bytes()).hexdigest() != digest:
            sys.exit("Invalid C radio payload: " + name)
        files.append("radio-c/" + name)
    target = BOX / "dist/TBox-antenna.zip"
    target.parent.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=target.parent) as tmp:
        staged = Path(tmp) / target.name
        with zipfile.ZipFile(staged, "w", zipfile.ZIP_DEFLATED) as archive:
            for name in files:
                info = zipfile.ZipInfo("TBox-antenna/" + name)
                info.create_system = 3
                info.external_attr = (0o100755 if name.endswith((".command", ".sh", "/adb")) else 0o100644) << 16
                source = BOX / "package-templates" / name if name.startswith("manage-") else BOX / name
                archive.writestr(info, source.read_bytes(), zipfile.ZIP_DEFLATED)
        with zipfile.ZipFile(staged) as archive:
            if archive.testzip() is not None:
                sys.exit("Invalid antenna archive")
        staged.replace(target)
    print("Published:", target)


if __name__ == "__main__":
    print("1. Publish ZIP\n2. Install via USB\n3. Uninstall via USB")
    choice = input("Select an option: ").strip()
    if len(choice) == 1 and choice.isdecimal():
        choice = str(int(choice))
    if choice == "1":
        publish()
    elif choice in ("2","3"):
        action = "install" if choice=="2" else "uninstall"
        if os.name == "nt":
            cmd = ["powershell.exe","-NoProfile","-ExecutionPolicy","Bypass","-File","host_win.ps1","-Action"]
        elif sys.platform == "darwin":
            cmd = ["/bin/bash","host_mac.sh"]
        else:
            sys.exit("USB operations require macOS or Windows.")
        subprocess.run([*cmd,action],cwd=BOX,check=True)
    else:
        sys.exit("Invalid option")
