#!/usr/bin/env python3
from pathlib import Path
import os
import platform
import subprocess
import sys
import tempfile
import zipfile

BOX = Path(__file__).resolve().parent / "TBox-remote"
PREPARE = BOX.parents[3] / "voyah-iran-installer/build/prepare-tbox.py"
DIST = BOX / "dist"


def device_action(remove):
    archive = DIST / "TBox-remote.zip"
    if not archive.is_file():
        sys.exit("Publish first (option 2).")
    if sys.platform == "darwin":
        name = "telemetry-install-darwin-" + {"x86_64":"amd64", "arm64":"arm64"}[platform.machine()]
    elif os.name == "nt":
        name = "telemetry-install-windows-amd64.exe"
    else:
        sys.exit("USB operations require macOS or Windows.")
    with tempfile.TemporaryDirectory(dir=DIST) as temp:
        with zipfile.ZipFile(archive) as package:
            package.extractall(temp)
        root = Path(temp) / "TBox-remote"
        installer = root / "dist" / name
        if sys.platform == "darwin":
            installer.chmod(0o755)
            (root / "tools/macos/adb").chmod(0o755)
        args = ["-uninstall"] if remove else sys.argv[1:]
        subprocess.run([installer, "-root", root, *args], cwd=BOX, check=True)


if __name__ == "__main__":
    print("1. Build only\n2. Build and publish ZIPs\n3. Install published ZIP via USB\n4. Uninstall via USB")
    choice = input("Select an option: ").strip()
    if len(choice) == 1 and choice.isdecimal():
        choice = str(int(choice))
    if choice in ("1", "2"):
        subprocess.run([sys.executable, PREPARE, *(["--build-only"] if choice=="1" else [])], check=True)
        print("Output:", DIST)
    elif choice in ("3", "4"):
        device_action(choice == "4")
    else:
        sys.exit("Invalid option")
