"""Standard-library transaction executed on the web host by deploy-static.py."""
from pathlib import Path, PurePosixPath
import fcntl, hashlib, json, os, shutil, subprocess, tarfile, uuid, tempfile

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest() if path.is_file() else None

def validate(names):
    for name in names:
        p = PurePosixPath(name)
        if not name or p.is_absolute() or '..' in p.parts or str(p) != name:
            raise ValueError('Invalid asset path')

def snapshot(web, manifest):
    validate(manifest)
    return {name: digest(Path(web) / name) for name in manifest}

def apply(web, manifest, expected, archive, backup, verify, guard):
    web, backup = Path(web), Path(backup)
    validate(manifest)
    changed = [n for n, h in manifest.items() if expected.get(n) != h]
    stage = Path(tempfile.mkdtemp(prefix='.web-deploy-stage-', dir=web.parent))
    try:
        # Extract only regular files explicitly included in this delta.
        with tarfile.open(archive) as bundle:
            members = bundle.getmembers()
            if len(members) != len(changed) or {m.name for m in members} != set(changed):
                raise ValueError('Delta inventory mismatch')
            for member in members:
                if not member.isfile():
                    raise ValueError('Non-file archive member')
                target = stage / member.name
                target.parent.mkdir(parents=True, exist_ok=True)
                with bundle.extractfile(member) as source, target.open('wb') as dest:
                    shutil.copyfileobj(source, dest)
        for name in changed:
            if digest(stage / name) != manifest[name]:
                raise ValueError('Delta checksum mismatch: ' + name)
        lock = web.parent / '.web-deploy.lock'
        with lock.open('a') as handle:
            fcntl.flock(handle, fcntl.LOCK_EX)
            if snapshot(web, manifest) != expected:
                raise RuntimeError('Server changed during upload; retry')
            before = guard()
            # A single rollback slot: replace it only once validation has succeeded.
            if backup.exists():
                shutil.rmtree(backup)
            backup.mkdir(parents=True)
            (backup / 'restore.json').write_text(json.dumps({
                'added': [n for n in changed if expected.get(n) is None],
                'previous': expected,
            }))
            committed = []
            try:
                # Cache inventory and service worker are published after their assets.
                for name in sorted(changed, key=lambda n: (n in ('precache.js', 'sw.js'), n)):
                    target = web / name
                    old = backup / 'files' / name
                    if target.exists():
                        old.parent.mkdir(parents=True, exist_ok=True)
                        shutil.copy2(target, old)
                    target.parent.mkdir(parents=True, exist_ok=True)
                    temp = target.with_name(target.name + '.deploy-' + uuid.uuid4().hex)
                    shutil.copyfile(stage / name, temp)
                    temp.chmod(0o644)
                    os.replace(temp, target)
                    committed.append(name)
                if snapshot(web, manifest) != manifest:
                    raise RuntimeError('Final inventory mismatch')
                verify(changed)
                if guard() != before:
                    raise RuntimeError('Unrelated service/config changed')
            except BaseException:
                for name in reversed(committed):
                    target, old = web / name, backup / 'files' / name
                    if old.exists():
                        shutil.copy2(old, target)
                    else:
                        target.unlink(missing_ok=True)
                raise
        return changed
    finally:
        shutil.rmtree(stage, ignore_errors=True)

def main(q):
    web = Path('/opt/voyah-remote/vi-remote')
    prefix='beta/' if q.get('beta') else ''
    if prefix: web=web/'beta'
    def guard():
        configs = ['/etc/voyah-remote/credentials.json', '/etc/nginx/sites-available/voyah-remote',
                   '/etc/nginx/sites-available/voyah-iran']
        return [subprocess.check_output(['systemctl', 'is-active', 'voyah-remote.service']).decode()] + [digest(Path(p)) for p in configs]
    def verify(names):
        for name in sorted(set(names) | {'precache.js', 'sw.js'}):
            data = subprocess.check_output(['curl', '--max-time', '20', '--resolve',
                'remote.voyah-iran.ir:443:127.0.0.1', '-fsS', 'https://remote.voyah-iran.ir/' + prefix + name])
            if hashlib.sha256(data).hexdigest() != q['manifest'][name]:
                raise RuntimeError('HTTPS mismatch: ' + name)
    if q['action'] == 'inspect':
        return snapshot(web, q['manifest'])
    if q['action'] == 'verify':
        if snapshot(web, q['manifest']) != q['manifest']:
            raise RuntimeError('Server inventory changed')
        guard()
        verify([])
        return {'changed': [], 'backup': None}
    try:
        changed = apply(web, q['manifest'], q['expected'], q['archive'], q['backup'], verify, guard)
        return {'changed': changed, 'backup': q['backup']}
    finally:
        Path(q['archive']).unlink(missing_ok=True)
