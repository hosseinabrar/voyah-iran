#!/usr/bin/env python3
"""Build portable developer kits; never include device backups, logs or credentials."""
from pathlib import Path
import hashlib,json,zipfile,subprocess,os,shutil
ROOT=Path(__file__).resolve().parent
REPO=ROOT.parents[2]
OUT=REPO.parent/'work/tbox-flash-release'

def main():
    from lib.common import firmware
    firmware()
    from lib.mpu import PYTHON_SHA
    runtime=ROOT/'tools/python-runtime.tar.gz'
    source=ROOT.parents[1]/'TBox/remote/TBox-remote/telemetry-payload/python-runtime.tar.gz'
    if not runtime.exists():
        if not source.exists() or hashlib.sha256(source.read_bytes()).hexdigest()!=PYTHON_SHA:
            raise RuntimeError('Prepare the audited TBox Python runtime before building')
        runtime.parent.mkdir(exist_ok=True);shutil.copyfile(source,runtime)
    if hashlib.sha256(runtime.read_bytes()).hexdigest()!=PYTHON_SHA:
        raise RuntimeError('Unexpected TBox Python runtime')
    env=dict(os.environ,GOOS='linux',GOARCH='arm64',CGO_ENABLED='0')
    subprocess.run(['go','build','-trimpath','-o',str(ROOT/'tools/guard-check'),str(ROOT/'device/guard.go'),str(ROOT/'device/guard_main.go')],check=True,env=env)
    OUT.mkdir(parents=True,exist_ok=True)
    for platform,ext in [('macos','command'),('windows','cmd')]:
        files=[ROOT/'flash.py',ROOT/'README.fa.txt',ROOT/'firmware/manifest.json',ROOT/'firmware/H97C3630812BP_2.2.2_12345.bin',ROOT/'tools/guard-check',ROOT/'tools/python-runtime.tar.gz']
        files+=[ROOT/('flash_'+mode+'.'+ext) for mode in ('mcu','mpu')]
        files+=sorted((ROOT/'lib').glob('*.py'))+sorted((ROOT/'device').glob('*.py'))+sorted((ROOT/'device').glob('*.sh'))
        names=['adb','NOTICE.txt'] if platform=='macos' else ['adb.exe','AdbWinApi.dll','AdbWinUsbApi.dll','libwinpthread-1.dll','NOTICE.txt']
        files += [ROOT/'tools'/platform/name for name in names]
        dest=OUT/('TBox-C-2.2.2-'+platform+'.zip')
        inventory={p.relative_to(ROOT).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in files}
        with zipfile.ZipFile(dest.with_suffix('.partial'),'w',zipfile.ZIP_DEFLATED,compresslevel=6) as z:
            for p in files:
                name='TBox-flash/'+p.relative_to(ROOT).as_posix()
                info=zipfile.ZipInfo.from_file(p,name)
                info.create_system=3
                executable=p.suffix=='.command' or p.name in ('adb','guard-check')
                info.external_attr=(0o100755 if executable else 0o100644)<<16
                info.compress_type=zipfile.ZIP_DEFLATED
                z.writestr(info,p.read_bytes())
            z.writestr('TBox-flash/package-files.json',json.dumps(inventory,indent=2)+'\n')
        dest.with_suffix('.partial').replace(dest)
        print(dest, dest.stat().st_size, 'bytes')
if __name__=='__main__':main()
