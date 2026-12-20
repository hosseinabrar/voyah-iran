#!/usr/bin/env python3
"""Build or update the existing gateway including push."""
from pathlib import Path
import getpass, hashlib, os, subprocess, sys, tempfile, uuid

PROJECT = Path(__file__).resolve().parent / "remote-gateway"
HOST = "193.242.125.144"


def build():
    dist = PROJECT / "dist"
    dist.mkdir(exist_ok=True)
    target = dist / "remote-gateway"
    subprocess.run(["go", "test", "./..."], cwd=PROJECT, check=True)
    with tempfile.TemporaryDirectory(dir=dist) as temp:
        output = Path(temp) / target.name
        subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w",
                        "-o", output, "."], cwd=PROJECT, check=True,
                       env=dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0"))
        output.replace(target)
    print("Built:", target, flush=True)
    return target


def password():
    if sys.platform == "darwin":
        saved = subprocess.run(["security", "find-generic-password", "-a", "root",
                                "-s", "voyah-remote-ssh-" + HOST, "-w"], capture_output=True, text=True)
        if not saved.returncode and saved.stdout.strip():
            return saved.stdout.rstrip("\n")
    return getpass.getpass("SSH password: ")


def publish(binary):
    try:
        import paramiko
    except ImportError:
        import venv
        env = Path.home() / ".voyah-iran" / "web-publish"
        python = env / ("Scripts/python.exe" if os.name == "nt" else "bin/python")
        if not python.exists():
            venv.create(env, with_pip=True)
        subprocess.run([python, "-m", "pip", "install", "paramiko"], check=True)
        import site
        site.addsitedir(subprocess.check_output([python, "-c",
            "import sysconfig; print(sysconfig.get_path('purelib'))"], text=True).strip())
        import paramiko
    name = "/opt/voyah-remote/.gateway-" + uuid.uuid4().hex
    digest = hashlib.sha256(binary.read_bytes()).hexdigest()
    with paramiko.SSHClient() as client:
        client.load_system_host_keys()
        client.connect(HOST, username="root", password=password(), timeout=15,
                       allow_agent=False, look_for_keys=False)
        with client.open_sftp() as sftp:
            try:
                sftp.put(str(binary), name)
                script = (PROJECT / "activate-release.sh").read_text(encoding="utf-8").replace("\r\n", "\n")
                stdin, stdout, stderr = client.exec_command(
                    f"bash -s -- {name} {digest} 2>&1", timeout=180)
                stdin.write(script)
                stdin.channel.shutdown_write()
                print(stdout.read().decode(), end="")
                if stdout.channel.recv_exit_status():
                    raise RuntimeError("Gateway deployment failed. " + stderr.read().decode())
            finally:
                try:
                    sftp.remove(name)
                except FileNotFoundError:
                    pass


if __name__ == "__main__":
    print("1. Build only\n2. Build and publish Remote Gateway")
    choice = input("Select an option: ").strip()
    if len(choice) == 1 and choice.isdecimal():
        choice = str(int(choice))
    if choice not in ("1", "2"):
        sys.exit("Invalid option")
    binary = build()
    if choice == "2":
        publish(binary)
