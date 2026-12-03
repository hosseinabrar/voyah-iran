"""Publish only the isolated biometric UX page using the existing rollback transaction."""
from pathlib import Path
import hashlib,io,json,shlex,subprocess,tarfile,uuid,time
import paramiko
HERE=Path(__file__).resolve().parent
REMOTE=HERE.parents[1]
HOST='193.242.125.144'
PREFIX='experiments/biometric-entry/'
started=time.monotonic()
result=subprocess.run(['security','find-generic-password','-a','root','-s','voyah-remote-ssh-'+HOST,'-w'],capture_output=True,text=True,check=True)
client=paramiko.SSHClient();client.load_system_host_keys()
client.connect(HOST,username='root',password=result.stdout.rstrip('\n'),timeout=15,allow_agent=False,look_for_keys=False)
result=None
source=(REMOTE/'server/deploy_static_remote.py').read_text()
def rpc(**q):
 code=source+'\nprint(json.dumps(main('+repr(q)+')))'
 stdin,out,err=client.exec_command('python3 -c '+shlex.quote(code),timeout=120)
 try:
  stdout,stderr=out.read().decode(),err.read().decode()
  if out.channel.recv_exit_status():raise RuntimeError(stderr or stdout)
  return json.loads(stdout)
 finally:stdin.close();out.close();err.close()
try:
 files={PREFIX+n:(HERE/n).read_bytes().replace(b'../../client/vi-remote/assets/',b'../../assets/') for n in ['index.html','style.css','entry.js','webauthn.js','manifest.webmanifest']}
 sftp=client.open_sftp()
 try:
  # Retain exact live cache entrypoints; never publish another in-progress release.
  for n in ['precache.js','sw.js']:
   with sftp.open('/opt/voyah-remote/vi-remote/'+n,'rb') as f:files[n]=f.read()
  manifest={n:hashlib.sha256(data).hexdigest() for n,data in files.items()}
  expected=rpc(action='inspect',manifest=manifest)
  changed=[n for n in files if manifest[n]!=expected[n]]
  if changed:
   stream=io.BytesIO()
   with tarfile.open(fileobj=stream,mode='w:gz') as archive:
    for n in changed:
     info=tarfile.TarInfo(n);info.size=len(files[n]);archive.addfile(info,io.BytesIO(files[n]))
   stream.seek(0);path='/root/vi-remote-delta-'+uuid.uuid4().hex+'.tgz'
   sftp.putfo(stream,path);sftp.chmod(path,0o600)
   rpc(action='apply',manifest=manifest,expected=expected,archive=path,backup='/root/vi-remote-previous')
  else:rpc(action='verify',manifest=manifest)
 finally:sftp.close()
 print(json.dumps({'changed':len(changed),'seconds':round(time.monotonic()-started,1),'url':'https://remote.voyah-iran.ir/'+PREFIX}))
finally:client.close()
