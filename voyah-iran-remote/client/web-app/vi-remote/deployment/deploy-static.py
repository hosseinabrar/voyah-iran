"""Incremental PWA-only deployment; one hash scan and one compressed delta upload."""
from pathlib import Path
import datetime, getpass, hashlib, io, json, os, shlex, subprocess, sys, tarfile, time, uuid
import paramiko

ROOT = Path(__file__).resolve().parent
HOST = '193.242.125.144'
REMOTE_WEB = '/opt/voyah-remote/vi-remote'
# Portable project-local state, outside Git; never store credentials here.

def inventory(web):
    result = {p.relative_to(web).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
              for p in sorted(web.rglob('*')) if p.is_file()}
    if not {'index.html', 'precache.js', 'sw.js'} <= result.keys():
        raise ValueError('Incomplete web build')
    return result

def bundle(web, names):
    data = io.BytesIO()
    with tarfile.open(fileobj=data, mode='w:gz') as archive:
        for name in names:
            archive.add(web / name, arcname=name, recursive=False)
    data.seek(0)
    return data

def save_state(path, manifest, remote_web=REMOTE_WEB):
    path.parent.mkdir(parents=True, exist_ok=True)
    state = {'host': HOST, 'web': remote_web, 'verifiedAt': datetime.datetime.now(datetime.timezone.utc).isoformat(), 'files': manifest}
    temp = path.with_suffix('.new')
    temp.write_text(json.dumps(state, ensure_ascii=False, indent=2) + '\n')
    os.replace(temp, path)

def deploy(password,channel,web):
    if channel not in ('stable','beta'):
        raise ValueError('Unknown channel')
    beta=channel=='beta'
    WEB=Path(web).resolve()
    if WEB.name != ('vi-beta' if beta else 'vi-remote'):
        raise ValueError('Unexpected web directory')
    REMOTE_WEB='/opt/voyah-remote/vi-remote'+('/beta' if beta else '')
    STATE=ROOT.parents[5]/'work/remote-deploy'/('beta.json' if beta else 'last-success.json')
    if ('vi-beta-static-' in (WEB/'precache.js').read_text())!=beta:
        raise ValueError('Wrong service worker channel')
    started = time.monotonic()
    manifest = inventory(WEB)
    try:
        saved = json.loads(STATE.read_text())
        previous = saved['files'] if saved.get('host') == HOST and saved.get('web') == REMOTE_WEB else {}
    except (OSError, ValueError, KeyError):
        previous = {}
    local_changes = sum(previous.get(n) != h for n, h in manifest.items())
    print('Local changes since verified release: %d' % local_changes, flush=True)
    client = paramiko.SSHClient()
    client.load_system_host_keys()
    client.connect(HOST, username='root', password=password, timeout=15, allow_agent=False, look_for_keys=False)
    client.get_transport().set_keepalive(10)
    source = (ROOT / 'deploy_static_remote.py').read_text()
    def remote(**q):
        q["beta"]=beta
        script = source + '\nprint(json.dumps(main(' + repr(q) + ')))'
        stdin, out, err = client.exec_command('python3 -c ' + shlex.quote(script), timeout=180)
        try:
            stdout, stderr = out.read().decode(), err.read().decode()
            if out.channel.recv_exit_status():
                raise RuntimeError(stderr or stdout)
            return json.loads(stdout)
        finally:
            stdin.close(); out.close(); err.close(); out.channel.close()
    try:
        # Actual remote hashes protect against stale local cache, failed releases,
        # manual server edits, and publication from another laptop.
        actual = remote(action='inspect', manifest=manifest)
        changed = [n for n, h in manifest.items() if actual.get(n) != h]
        print('Changed: %d/%d files' % (len(changed), len(manifest)), flush=True)
        if changed:
            stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%d-%H%M%S') + '-' + uuid.uuid4().hex[:8]
            archive = '/root/vi-remote-delta-' + stamp + '.tgz'
            data = bundle(WEB, changed)
            sftp = client.open_sftp()
            try:
                sftp.putfo(data, archive)
                sftp.chmod(archive, 0o600)
            finally:
                sftp.close()
            print('Uploaded %d bytes in one delta' % data.getbuffer().nbytes, flush=True)
            result = remote(action='apply', manifest=manifest, expected=actual, archive=archive,
                            backup='/root/vi-beta-previous' if beta else '/root/vi-remote-previous')
        else:
            result = remote(action='verify', manifest=manifest)
        save_state(STATE, manifest, REMOTE_WEB)
        print('DONE: %d files changed; %.1fs; backup: %s' %
              (len(changed), time.monotonic()-started, result['backup']), flush=True)
        return result
    finally:
        client.close()

if __name__ == '__main__':
    if len(sys.argv)!=3 or sys.argv[1] not in ('stable','beta'):
        sys.exit("Run publish-vi-remote instead.")
    saved = subprocess.run(['security', 'find-generic-password', '-a', 'root',
        '-s', 'voyah-remote-ssh-' + HOST, '-w'], capture_output=True, text=True) if sys.platform == 'darwin' else None
    password = saved.stdout.rstrip('\n') if saved and saved.returncode == 0 else getpass.getpass('SSH password: ')
    deploy(password, sys.argv[1], sys.argv[2])
