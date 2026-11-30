#!/usr/bin/env python3
"""Build a self-contained release installer ZIP; never connects to a device."""
from pathlib import Path
import argparse
import hashlib
import os
import subprocess
import sys
import tempfile
import zipfile

BOX = Path(__file__).resolve().parent
REMOTE = BOX.parents[1]
PAYLOAD = '''bootstrap.sh climate_commands.py control-plans.json control_engine.py
control_parameters.py install.sh location-read.py mpu_auth.py native-check.sh
native-libs-source.json native-libs.tar.gz oem-env.sh python-runtime
python-runtime.tar.gz run-service sms-pdu.py sms-runtime.py uninstall.sh
vi-remote-agent vi-remote-collector vns-battery vns-battery.py vns-control
vns-control.py x_state.py'''.split()
LAUNCHERS = ['install_mac.command', 'install_win.cmd', 'uninstall_mac.command', 'uninstall_win.cmd']
TARGETS = [('darwin', 'arm64'), ('darwin', 'amd64'), ('windows', 'amd64')]
TOOLS = {'macos': ['adb', 'NOTICE.txt'],
         'windows': ['adb.exe', 'AdbWinApi.dll', 'AdbWinUsbApi.dll', 'libwinpthread-1.dll', 'NOTICE.txt']}


def run(*args, **kwargs):
    subprocess.run(list(args), check=True, cwd=REMOTE, **kwargs)


def build():
    for helper in ('package-battery-runtime.py', 'package-python-runtime.py'):
        run(sys.executable, str(BOX / 'native' / helper))
    (BOX / 'dist').mkdir(exist_ok=True)
    jobs = [('linux', 'arm64', 'telemetry-agent', BOX / 'telemetry-payload/vi-remote-agent'),
            ('linux', 'arm64', 'telemetry-collector', BOX / 'telemetry-payload/vi-remote-collector')]
    for system, arch in TARGETS:
        suffix = '.exe' if system == 'windows' else ''
        jobs.append((system, arch, 'telemetry-installer', BOX / 'dist' / f'telemetry-install-{system}-{arch}{suffix}'))
    for system, arch, source, output in jobs:
        print(f'Building {source}: {system}/{arch}', flush=True)
        run('go', 'build', '-trimpath', '-ldflags=-s -w', '-o', str(output),
            './TBox/TBox-remote/' + source,
            env={**os.environ, 'CGO_ENABLED': '0', 'GOOS': system, 'GOARCH': arch})


def package(output):
    files = {name: BOX / name for name in LAUNCHERS}
    files.update({'telemetry-payload/' + name: BOX / 'telemetry-payload' / name for name in PAYLOAD})
    for system, arch in TARGETS:
        name = f'dist/telemetry-install-{system}-{arch}' + ('.exe' if system == 'windows' else '')
        files[name] = BOX / name
    for platform, names in TOOLS.items():
        for name in names:
            files[f'tools/{platform}/{name}'] = BOX.parent / 'TBox-antenna/tools' / platform / name
    for name, source in files.items():
        if not source.is_file() or source.stat().st_size == 0:
            raise ValueError('Missing or empty package dependency: ' + name)
    # Explicit allowlist excludes dumps, credentials, logs, diagnostics and old agents.
    sums = ''.join(hashlib.sha256(files['telemetry-payload/' + name].read_bytes()).hexdigest()
                   + '  ' + name + '\n' for name in sorted(PAYLOAD))
    (BOX / 'telemetry-payload/SHA256SUMS').write_text(sums)
    output.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(prefix=output.name + '.', suffix='.new', dir=output.parent)
    os.close(fd)
    try:
        with zipfile.ZipFile(tmp, 'w', zipfile.ZIP_DEFLATED, compresslevel=6) as z:
            for name, source in sorted(files.items()):
                info = zipfile.ZipInfo.from_file(source, 'TBox-remote/' + name)
                executable = name.endswith('.command') or name.startswith('dist/') or name.endswith('/adb') or (name.startswith('telemetry-payload/') and source.stat().st_mode & 0o111)
                info.create_system = 3
                info.external_attr = (0o100755 if executable else 0o100644) << 16
                info.compress_type = zipfile.ZIP_DEFLATED
                z.writestr(info, source.read_bytes())
            z.writestr('TBox-remote/telemetry-payload/SHA256SUMS', sums)
        with zipfile.ZipFile(tmp) as z:
            if z.testzip() is not None:
                raise ValueError('ZIP integrity validation failed')
            for row in sums.splitlines():
                digest, name = row.split('  ', 1)
                if hashlib.sha256(z.read('TBox-remote/telemetry-payload/' + name)).hexdigest() != digest:
                    raise ValueError('Payload checksum mismatch: ' + name)
        os.replace(tmp, output)
    finally:
        Path(tmp).unlink(missing_ok=True)
    print(f'Created: {output}\nFiles: {len(files)+1}\nSize: {output.stat().st_size / 1024 / 1024:.1f} MiB')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, default=BOX / 'dist/TBox-remote.zip')
    args = parser.parse_args()
    build()
    package(args.output.resolve())
