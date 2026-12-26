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
import shutil

BOX = Path(__file__).resolve().parent
REMOTE = BOX.parents[2]
PAYLOAD = """SECURITY-NOTICE.txt bootstrap.sh install.sh install-files.sh log-retention.sh install-status.sh x-to-c-fixes.sh install-guard.sh
native-check.sh native-libs-source.json native-libs.tar.gz oem-env.sh python-runtime
run-service factory-network.sh factory-domains.txt no-network-reboot.sh no-network-reboot.xml no-network-sysmonitor.xml uninstall.sh ivi-2.0.7.bin ivi-2.2.2.bin ivi-prebuilt.json sms-2.0.7.bin sms-2.2.2.bin sms-prebuilt.json
radio-prebuilt.tar.gz vi-setup vi-remote-agent vi-remote-collector
vns-battery vns-control r7""".split()
ALIASES = {'vi-remote-agent': 'r1', 'vi-remote-collector': 'r2', 'vns-control': 'r3', 'vns-battery': 'r4', 'python-runtime': 'r5'}
LAUNCHERS = ['manage-remote.command', 'manage-remote.cmd']
TARGETS = [('darwin', 'arm64'), ('darwin', 'amd64'), ('windows', 'amd64')]
TOOLS = {'macos': ['adb', 'NOTICE.txt'],
         'windows': ['adb.exe', 'AdbWinApi.dll', 'AdbWinUsbApi.dll', 'libwinpthread-1.dll', 'NOTICE.txt']}


def run(*args, **kwargs):
    subprocess.run(list(args), check=True, cwd=REMOTE, **kwargs)


def authority_public(authority):
    if not authority or not authority.is_file():
        raise ValueError('VI_TBOX_SIGNING_KEY or --signing-key is required; never package this private key')
    return subprocess.check_output(['go', 'run', './TBox/remote/TBox-remote/build-tools/install-sign', '--action', 'public',
                                    '--authority', str(authority)], cwd=REMOTE, text=True).strip()


def compiler_command(garble, system):
    # Host installers use standard Go binaries with normal diagnostic metadata.
    # Obfuscation is reserved for the Linux program deployed on the TBox.
    return [garble,'-literals','-tiny','build'] if system=='linux' else ['go','build']


def preflight(garble):
    """Exercise the actual cross-linker and assembler before preparing payloads."""
    for tool in ('go','git','clang'):
        if not shutil.which(tool):
            raise RuntimeError('Missing build executable: '+tool+'; run installer Publish to install prerequisites.')
    root=BOX/'dist/.build-tools'
    root.mkdir(parents=True,exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='preflight-',dir=root) as folder:
        folder=Path(folder)
        asm=folder/'probe.S';asm.write_bytes(b'.text\n.global vi_probe\nvi_probe:\n ret\n')
        run('clang','-target','aarch64-linux-gnu','-c',str(asm),'-o',str(folder/'probe.o'))
        source=folder/'main.go';source.write_bytes(b'package main\nfunc main(){println("build probe")}\n')
        for system,arch in [('linux','arm64'),*TARGETS]:
            print('Checking '+('protected' if system=='linux' else 'standard')+' compiler: '+system+'/'+arch,flush=True)
            run(*compiler_command(garble,system),'-trimpath','-buildvcs=false',*(['-ldflags=-s -w'] if system=='linux' else []),
                '-o',str(folder/('probe.exe' if system=='windows' else 'probe')),str(source),
                env={**os.environ,'CGO_ENABLED':'0','GOOS':system,'GOARCH':arch,'GOGARBLE':'command-line-arguments'})


def build(public, storage_root):
    garble = os.environ.get('VI_GARBLE') or shutil.which('garble')
    if not garble:
        tool_dir = BOX / 'dist/.build-tools'
        tool_dir.mkdir(parents=True, exist_ok=True)
        garble = str(tool_dir / ('garble.exe' if os.name == 'nt' else 'garble'))
        if not Path(garble).is_file():
            run('go', 'install', 'mvdan.cc/garble@v0.18.0', env={**os.environ, 'GOBIN': str(tool_dir)})
    if 'v0.18.0' not in subprocess.check_output([garble, 'version'], text=True):
        raise ValueError('Expected pinned garble v0.18.0')
    preflight(garble)
    run(sys.executable, str(BOX / 'native/package-storage-root.py'), '--root', str(storage_root))
    for helper in ('package-battery-runtime.py', 'package-sms-prebuilt.py', 'package-radio-prebuilt.py', 'package-presentation-prebuilt.py'):
        run(sys.executable, str(BOX / 'native' / helper))
    run(sys.executable, str(BOX / 'native/package-native-data.py'))
    (BOX / 'dist').mkdir(exist_ok=True)
    jobs = [('linux', 'arm64', 'telemetry-native', BOX / 'telemetry-payload/r7'),
            ('linux', 'arm64', 'telemetry-setup', BOX / 'telemetry-payload/vi-setup'),
            ('linux', 'arm64', 'telemetry-agent', BOX / 'telemetry-payload/vi-remote-agent'),
            ('linux', 'arm64', 'telemetry-collector', BOX / 'telemetry-payload/vi-remote-collector')]
    for system, arch in TARGETS:
        suffix = '.exe' if system == 'windows' else ''
        jobs.append((system, arch, 'telemetry-installer', BOX / 'dist' / f'telemetry-install-{system}-{arch}{suffix}'))
    for system, arch, source, output in jobs:
        print(f'Building {source}: {system}/{arch}', flush=True)
        flags = ('-s -w' if system=='linux' else '') + (' -X main.installAuthority=' + public if source in ('telemetry-installer','telemetry-setup','telemetry-agent') else '')
        run(*compiler_command(garble,system), *(['-tags=vi_storage_root'] if source == 'telemetry-agent' else []), '-trimpath', '-buildvcs=false', '-ldflags=' + flags, '-o', str(output),
            './TBox/remote/TBox-remote/' + source,
            env={**os.environ, 'GOGARBLE': 'voyah/remote', 'CGO_ENABLED': '0', 'GOOS': system, 'GOARCH': arch})


def release_bytes(source):
    data=source.read_bytes()
    # Git on Windows can check scripts out with CRLF; target is always Linux.
    return data.replace(b'\r\n',b'\n') if source.suffix in ('.sh','.txt','.xml','.tsv','.service','.timer') or data.startswith(b'#!') else data


def package(output, authority, storage_root):
    storage_secret = storage_root.read_bytes()
    files = {name: BOX / 'package-templates' / name for name in LAUNCHERS}
    files.update({'telemetry-payload/' + ALIASES.get(name,name): BOX / 'telemetry-payload' / name for name in PAYLOAD})
    for system, arch in TARGETS:
        name = f'dist/telemetry-install-{system}-{arch}' + ('.exe' if system == 'windows' else '')
        files[name] = BOX / name
    for platform, names in TOOLS.items():
        for name in names:
            files[f'tools/{platform}/{name}'] = BOX.parents[1]/'antenna/TBox-antenna/tools' / platform / name
    for name, source in files.items():
        if not source.is_file() or source.stat().st_size == 0:
            raise ValueError('Missing or empty package dependency: ' + name)
    contents={name:release_bytes(source) for name,source in files.items()}
    # Fail closed if a later build change accidentally restores readable product code.
    if any(n.endswith('.py') or n.endswith('/control-plans.json') or n.endswith('python-runtime.tar.gz') for n in files):
        raise ValueError('Product source leaked into release')
    for name in ('vi-remote-agent', 'vi-remote-collector', 'vi-setup', 'r7'):
        data = (BOX / 'telemetry-payload' / name).read_bytes()
        if storage_secret in data:
            raise ValueError('Unprotected storage root in binary: ' + name)
        for marker in (b'voyah/remote/', b'receiveWakeSMS', b'control_engine.py', b'_ZN8ProxyLib8VnsProxy'):
            if marker in data:
                raise ValueError('Protection audit failed: ' + name)
    # Explicit allowlist excludes dumps, credentials, logs, diagnostics and old agents.
    sums = ''.join(hashlib.sha256(contents['telemetry-payload/' + ALIASES.get(name,name)]).hexdigest()
                   + '  ' + ALIASES.get(name,name) + '\n' for name in sorted(PAYLOAD))
    (BOX / 'telemetry-payload/SHA256SUMS').write_bytes(sums.encode())
    # Sign exactly the archive allowlist, not unrelated files in a working tree.
    with tempfile.TemporaryDirectory(prefix='install-sign-', dir=BOX / 'dist') as temp:
        import shutil
        stage = Path(temp)
        for name in PAYLOAD:
            (stage / ALIASES.get(name,name)).write_bytes(contents['telemetry-payload/' + ALIASES.get(name,name)])
        run('go', 'run', './TBox/remote/TBox-remote/build-tools/install-sign', '--action', 'sign', '--authority', str(authority),
            '--payload', str(stage), '--release', hashlib.sha256(sums.encode()).hexdigest())
        for name in ('manifest.json', 'manifest.sig'):
            shutil.copyfile(stage / name, BOX / 'telemetry-payload' / name)
            files['telemetry-payload/' + name] = BOX / 'telemetry-payload' / name
            contents['telemetry-payload/' + name] = files['telemetry-payload/' + name].read_bytes()
    output.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(prefix=output.name + '.', suffix='.new', dir=output.parent)
    os.close(fd)
    try:
        with zipfile.ZipFile(tmp, 'w', zipfile.ZIP_DEFLATED, compresslevel=6) as z:
            for name, source in sorted(files.items()):
                info = zipfile.ZipInfo.from_file(source, 'TBox-remote/' + name)
                executable = name.endswith('.command') or name.startswith('dist/') or name.endswith('/adb') or (name.startswith('telemetry-payload/') and (contents[name].startswith((b'#!',b'\x7fELF'))))
                info.create_system = 3
                info.external_attr = (0o100755 if executable else 0o100644) << 16
                info.compress_type = zipfile.ZIP_DEFLATED
                z.writestr(info, contents[name])
            z.writestr('TBox-remote/telemetry-payload/SHA256SUMS', sums)
        with zipfile.ZipFile(tmp) as z:
            if z.testzip() is not None:
                raise ValueError('ZIP integrity validation failed')
            for row in sums.splitlines():
                digest, name = row.split('  ', 1)
                if hashlib.sha256(z.read('TBox-remote/telemetry-payload/' + name)).hexdigest() != digest:
                    raise ValueError('Payload checksum mismatch: ' + name)
        os.replace(tmp, output)
        # APK payload contains no host tools, operator certificate or signing key.
        headunit = BOX / 'dist/headunit-payload.zip'
        headunit_tmp = headunit.with_suffix('.zip.new')
        try:
            with zipfile.ZipFile(headunit_tmp, 'w', zipfile.ZIP_DEFLATED, compresslevel=6) as z:
                for name, source in sorted(files.items()):
                    if name.startswith('telemetry-payload/'):
                        info=zipfile.ZipInfo(name.removeprefix('telemetry-payload/'))
                        info.create_system=3
                        executable=contents[name].startswith((b'#!',b'\x7fELF'))
                        info.external_attr=(0o100755 if executable else 0o100644)<<16
                        info.compress_type=zipfile.ZIP_DEFLATED
                        z.writestr(info, contents[name])
                z.writestr('SHA256SUMS', sums)
            with zipfile.ZipFile(headunit_tmp) as z:
                if z.testzip() is not None: raise ValueError('Headunit payload integrity failure')
            os.replace(headunit_tmp, headunit)
        finally:
            headunit_tmp.unlink(missing_ok=True)
    finally:
        Path(tmp).unlink(missing_ok=True)
    print(f'Created: {output}\nFiles: {len(files)+1}\nSize: {output.stat().st_size / 1024 / 1024:.1f} MiB')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--build-only', action='store_true')
    parser.add_argument('--output', type=Path, default=BOX / 'dist/TBox-remote.zip')
    parser.add_argument('--storage-root', type=Path, default=os.environ.get('VI_TBOX_STORAGE_ROOT'))
    parser.add_argument('--signing-key', type=Path, default=os.environ.get('VI_TBOX_SIGNING_KEY',str(BOX/'build-inputs/keys/authority.key')))
    args = parser.parse_args()
    authority = args.signing_key.resolve() if args.signing_key else None
    public = authority_public(authority)
    storage_root = args.storage_root.resolve() if args.storage_root else authority.parent / "storage-root.key"
    build(public, storage_root)
    if not args.build_only:
        package(args.output.resolve(), authority, storage_root)
