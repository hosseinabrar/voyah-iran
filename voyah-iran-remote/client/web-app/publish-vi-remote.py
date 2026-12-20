#!/usr/bin/env python3
"""Publish the working tree's web client to one selected channel."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent / "vi-remote"


def deployment_python():
    if subprocess.run([sys.executable, "-c", "import paramiko"],
                      stderr=subprocess.DEVNULL).returncode == 0:
        return sys.executable
    env = Path.home() / ".voyah-iran" / "web-publish"
    python = env / ("Scripts/python.exe" if os.name == "nt" else "bin/python")
    if not python.exists():
        subprocess.run([sys.executable, "-m", "venv", str(env)], check=True)
    if subprocess.run([python, "-c", "import paramiko"], stderr=subprocess.DEVNULL).returncode:
        subprocess.run([python, "-m", "pip", "install", "paramiko"], check=True)
    return python


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--dry-run", action="store_true", help="Prepare local files without uploading")
    args = parser.parse_args()
    print("1. Publish public version\n2. Publish beta")
    choice = input("Select an option: ").strip()
    if len(choice) == 1 and choice.isdecimal():
        choice = str(int(choice))
    if choice not in ("1", "2"):
        sys.exit("Invalid option. Nothing published.")
    stable = choice == "1"
    name = "vi-remote" if stable else "vi-beta"
    url = "https://remote.voyah-iran.ir/" + ("" if stable else "beta/")
    print("Destination:", url)
    print("Source:", ROOT / "src")
    dist = ROOT / "dist"
    dist.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dist) as temp:
        web = Path(temp) / name
        shutil.copytree(ROOT / "src", web, ignore=shutil.ignore_patterns(
            "artwork", "tests", "README*", "ASSETS.txt", ".*", "__pycache__", "*.log"))
        subprocess.run([sys.executable, ROOT / "deployment/prepare-web-cache.py", web], check=True)
        html = (web / "index.html").read_text(encoding="utf-8")
        if 'src="channel.js"' not in html or not (web / "channel.js").is_file():
            sys.exit("Channel switch missing. Publish stopped.")
        if f"{name}-static-" not in (web / "precache.js").read_text():
            sys.exit("Cache channel mismatch.")
        print("Navigation:", "More" if 'data-page="more"' in html else "Messages")
        if not args.dry_run:
            if stable and input("Publish this version to all users? Type PUBLIC: ").strip() != "PUBLIC":
                sys.exit("Publish cancelled.")
            subprocess.run([deployment_python(), ROOT / "deployment/deploy-static.py",
                            "stable" if stable else "beta", web], check=True)
        target = dist / name
        previous = Path(temp) / "previous"
        if target.exists():
            target.rename(previous)
        try:
            web.rename(target)
        except OSError:
            if previous.exists():
                previous.rename(target)
            raise
        print("Local output:", target)
        print("Dry run complete. Nothing uploaded." if args.dry_run else "Published and verified.")


if __name__ == "__main__":
    try:
        main()
    except (KeyboardInterrupt, EOFError):
        sys.exit("Operation cancelled.")
    except (OSError, subprocess.CalledProcessError) as error:
        sys.exit(f"Publisher failed: {error}")
