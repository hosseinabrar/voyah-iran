#!/usr/bin/env python3
"""Shared Windows/macOS publish prerequisite. Never contacts a vehicle."""
from pathlib import Path
import json,os,shutil,subprocess,sys,zipfile,venv,hashlib,time
from contextlib import contextmanager
REPO=Path(__file__).resolve().parents[2]
BOX=REPO/'voyah-iran-remote/TBox/remote/TBox-remote'
CONFIG=Path(__file__).with_name('TBoxBuild.local.json')

def configuration():
    cfg=json.loads(CONFIG.read_text(encoding='utf-8-sig')) if CONFIG.exists() else {}
    def path(name,env,default=None):
        value=os.environ.get(env) or cfg.get(name) or default
        if not value:return None
        p=Path(os.path.expandvars(str(value))).expanduser()
        return p.resolve() if p.is_absolute() else (CONFIG.parent/p).resolve()
    authority=path('SigningKey','VI_TBOX_SIGNING_KEY',BOX/'build-inputs/keys/authority.key')
    storage=path('StorageRoot','VI_TBOX_STORAGE_ROOT',authority.parent/'storage-root.key' if authority else None)
    inputs=path('InputsRoot','VI_TBOX_INPUT_ROOT',BOX/'build-inputs/sources')
    return authority,storage,inputs

def secure_checkout_keys(authority,storage):
    # Git cannot preserve private Unix modes/Windows ACLs. Tighten only our
    # explicitly repository-managed copies, never arbitrary external paths.
    for key in (authority,storage):
        if key.parent.resolve()!=(BOX/'build-inputs/keys').resolve():continue
        if os.name!='nt':key.chmod(0o600);continue
        script=r"""
$ErrorActionPreference='Stop'
$path=$env:VI_BUILD_KEY_PATH
# Build a fresh DACL: never persist owner/group/SACL through Set-Acl.
# The latter can request SeSecurityPrivilege even on an already private file.
$acl=New-Object Security.AccessControl.FileSecurity
$acl.SetAccessRuleProtection($true,$false)
$sids=@([Security.Principal.WindowsIdentity]::GetCurrent().User.Value,'S-1-5-18','S-1-5-32-544')
foreach($id in $sids){
 $sid=New-Object Security.Principal.SecurityIdentifier($id)
 $rule=New-Object Security.AccessControl.FileSystemAccessRule($sid,'FullControl','Allow')
 $acl.AddAccessRule($rule)
}
[IO.File]::SetAccessControl($path,$acl)
$actual=[IO.File]::GetAccessControl($path,[Security.AccessControl.AccessControlSections]::Access)
if(-not $actual.AreAccessRulesProtected){throw 'Build key ACL still inherits permissions.'}
$seen=@()
foreach($rule in $actual.GetAccessRules($true,$true,[Security.Principal.SecurityIdentifier])){
 if($rule.AccessControlType -ne 'Allow' -or $rule.IdentityReference.Value -notin $sids){
  throw 'Unexpected build key access rule after restricting permissions.'
 }
 $seen+=$rule.IdentityReference.Value
}
foreach($id in $sids){if($id -notin $seen){throw 'Missing build key access rule.'}}
"""
        subprocess.run(['powershell','-NoProfile','-NonInteractive','-Command',script],
                       env={**os.environ,'VI_BUILD_KEY_PATH':str(key)},check=True)


@contextmanager
def build_lock():
    root=BOX/'dist';root.mkdir(parents=True,exist_ok=True)
    with (root/'.publish-build.lock').open('a+b') as f:
        f.seek(0,2)
        if f.tell()==0:f.write(b'0');f.flush()
        f.seek(0)
        try:
            if os.name=='nt':
                import msvcrt
                msvcrt.locking(f.fileno(),msvcrt.LK_NBLCK,1)
            else:
                import fcntl
                fcntl.flock(f,fcntl.LOCK_EX|fcntl.LOCK_NB)
        except OSError:raise RuntimeError('Another TBox publish is running in this checkout')
        try:yield
        finally:
            f.seek(0)
            if os.name=='nt':msvcrt.locking(f.fileno(),msvcrt.LK_UNLCK,1)
            else:fcntl.flock(f,fcntl.LOCK_UN)


def file_digest(path):
    h=hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda:f.read(1024*1024),b''):h.update(block)
    return h.hexdigest()

def input_fingerprint(authority,storage,inputs):
    # Include source changes, deletions and new non-ignored files; no timestamps.
    raw=subprocess.check_output(['git','ls-files','-z','--cached','--others','--exclude-standard',
        '--','voyah-iran-remote','voyah-iran-installer/build'],cwd=REPO)
    paths={REPO/os.fsdecode(name) for name in raw.split(b'\0') if name}
    paths.update((authority,storage,Path(__file__).resolve()))
    paths.update(p for p in inputs.rglob('*') if p.is_file())
    h=hashlib.sha256()
    for path in sorted(paths,key=str):
        h.update(str(path).encode());h.update(b'\0')
        h.update((file_digest(path) if path.is_file() else 'missing').encode())
    h.update(str((sys.version,sys.platform,os.environ.get('VI_GARBLE'))).encode())
    for tool,args in [('go',['version']),('clang',['--version']),('git',['--version'])]:
        h.update(subprocess.check_output([tool,*args]))
    return h.hexdigest()

def reusable_build(receipt,fingerprint,outputs):
    try:
        saved=json.loads(receipt.read_text(encoding='utf-8'))
        return (0<=time.time()-saved['created']<600 and saved['input']==fingerprint and
                saved['outputs']=={str(p):file_digest(p) for p in outputs})
    except (OSError,ValueError,KeyError,TypeError):return False

def record_build(receipt,fingerprint,outputs):
    data={'created':time.time(),'input':fingerprint,'outputs':{str(p):file_digest(p) for p in outputs}}
    temp=receipt.with_suffix('.tmp')
    temp.write_text(json.dumps(data),encoding='utf-8');temp.replace(receipt)


def prepare():
    if sys.version_info<(3,9):raise RuntimeError('TBox build requires Python 3.9 or newer')
    authority,storage,inputs=configuration()
    if authority is None or not authority.is_file():
        raise RuntimeError('Configure the EXISTING TBox SigningKey in build/TBoxBuild.local.json or VI_TBOX_SIGNING_KEY. Never generate a replacement key for a publish.')
    if storage is None or not storage.is_file() or storage.stat().st_size!=32:
        raise RuntimeError('Configure the EXISTING 32-byte StorageRoot (VI_TBOX_STORAGE_ROOT); retain the deployed key.')
    secure_checkout_keys(authority,storage)
    for tool in ('go','clang','git'):
        if not shutil.which(tool):raise RuntimeError('TBox build prerequisite missing: '+tool)
    try:__import__('elftools')
    except ImportError:
        if os.environ.get('VI_TBOX_PYTHON_READY')=='1':raise RuntimeError('TBox Python environment is missing pyelftools')
        runtime=REPO/'voyah-iran-installer/.build/tbox-python'
        python=runtime/('Scripts/python.exe' if os.name=='nt' else 'bin/python')
        if not python.is_file():venv.EnvBuilder(with_pip=True).create(runtime)
        subprocess.run([str(python),'-m','pip','install','pyelftools==0.32'],check=True)
        subprocess.run([str(python),str(Path(__file__).resolve()),*sys.argv[1:]],
                       env={**os.environ,'VI_TBOX_PYTHON_READY':'1'},check=True)
        return
    sources=['tbox-x-remote-runtime-20261117/manifest.json',
        'tbox-enablement-20261108/radio-audit/binaries/hrild','tbox-install-inputs/c-2.2.2/rild',
        'tbox-radio-repair-20261114/X-md1img.img.raw','tbox-radio-repair-20261114/X-md1dsp.img.raw',
        'tbox-signal-live-20261204/ivi-x','charge-live-20261127/ivi']
    missing=[name for name in sources if not (inputs/name).is_file()]
    if missing:raise RuntimeError('Missing private TBox inputs under InputsRoot: '+', '.join(missing))
    env=dict(os.environ,VI_TBOX_SIGNING_KEY=str(authority),VI_TBOX_STORAGE_ROOT=str(storage),VI_TBOX_INPUT_ROOT=str(inputs))
    # No cached payload fallback: any child failure aborts publish before Gradle.
    with build_lock():
        if '--build-only' in sys.argv[1:]:
            subprocess.run([sys.executable,str(BOX/'build-release.py'),'--build-only'],cwd=REPO,env=env,check=True)
            return
        receipt=BOX/'dist/.publish-reuse.json'
        outputs=[BOX/'dist/headunit-payload.zip',BOX/'dist/TBox-remote.zip']
        fingerprint=input_fingerprint(authority,storage,inputs)
        if reusable_build(receipt,fingerprint,outputs):
            print('Reusing verified unchanged TBox payload from the preceding build.',flush=True)
            return
        receipt.unlink(missing_ok=True)
        print('Building fresh signed TBox payload before Android...',flush=True)
        subprocess.run([sys.executable,str(BOX/'build-release.py')],cwd=REPO,env=env,check=True)
        bundle=BOX/'dist/headunit-payload.zip'
        with zipfile.ZipFile(bundle) as z:
            if z.testzip() is not None:raise RuntimeError('TBox payload ZIP integrity failure')
            for name in ('manifest.json','manifest.sig','SHA256SUMS','r1','r2','r3','r4','r5','r7'):
                if not z.getinfo(name).file_size:raise RuntimeError('Missing TBox payload member: '+name)
        # Some tracked generated binaries are refreshed by the build. Record final state.
        record_build(receipt,input_fingerprint(authority,storage,inputs),outputs)
    print('Fresh TBox payload ready for APK packaging.',flush=True)

if __name__=='__main__':
    try:prepare()
    except (RuntimeError,OSError,ValueError,subprocess.CalledProcessError,zipfile.BadZipFile,KeyError) as e:
        print('TBox build failed: '+str(e),file=sys.stderr);sys.exit(1)
