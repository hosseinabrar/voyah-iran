#!/usr/bin/env python
# Python 2.7/3. Version-selected prebuilt file overlay; no runtime binary patching.
from __future__ import print_function
import fcntl, hashlib, json, os, subprocess, sys, time
import xml.etree.ElementTree as ET
BASE='/data/vi-remote/sms-runtime'
def digest(b):return hashlib.sha256(b).hexdigest()
def read(p):
 with open(p,'rb') as f:return f.read()
def write(p,b,mode=0o600):
 with open(p+'.new','wb') as f:f.write(b);f.flush();os.fsync(f.fileno())
 os.chmod(p+'.new',mode);os.rename(p+'.new',p)

def restart(name):
 # Factory process supervisor owns rild/hrild. Never terminate ql_rild/modem.
 try:pids=subprocess.check_output(['pidof',name]).decode().split()
 except subprocess.CalledProcessError:pids=[]
 for pid in pids:os.kill(int(pid),15)
def running_expected(target,expected):
 try:pids=subprocess.check_output(['pidof',os.path.basename(target)]).decode().split()
 except subprocess.CalledProcessError:return False
 try:return bool(pids) and all(digest(read('/proc/'+pid+'/exe'))==expected for pid in pids)
 except IOError:return False
def compatible():
 try:
  out=subprocess.check_output(['busctl','--address='+os.environ.get('VI_OEM_BUS_ADDRESS','unix:path=/tmp/.hirain-dbus'),'--no-pager','--timeout=2','introspect','gdbus.hcommon.rild','/gdbus/hcommon/rild','gdbus.hcommon.rild.sms']).decode()
  return '.sendSms' in out and '.receiveSms' in out
 except (OSError,subprocess.CalledProcessError):return False

def restore():
 if not os.path.exists(BASE+'/mount.json'):return
 state=json.loads(read(BASE+'/mount.json').decode());target=state['target']
 if state.get('boot') and state['boot']!=read('/proc/sys/kernel/random/boot_id').decode().strip():os.remove(BASE+'/mount.json');return
 current=digest(read(target))
 if current!=state['patched']:
  if current==state.get('underlying'):os.remove(BASE+'/mount.json');return
  legacy=BASE+'/before-'+current
  if not state.get('boot') and os.path.isfile(legacy) and digest(read(legacy))==current:
   os.remove(BASE+'/mount.json');return
  raise ValueError('SMS overlay changed; refusing to unmount another owner')
 subprocess.check_call(['umount','-l',target]);os.remove(BASE+'/mount.json');restart(os.path.basename(target))

def prepare():
 if not os.path.isdir(BASE):os.makedirs(BASE,0o700)
 target=next((p for p in ['/mnt/hirain_app/usr/bin/hrild','/mnt/hirain_app/usr/bin/rild'] if os.path.isfile(p)),None)
 if not target:raise ValueError('OEM SMS service missing')
 source=read(target)
 version_path=next((p for p in ['/mnt/hirain_app/usr/etc/software_versions.xml','/mnt/hirain_app/etc/software_versions.xml'] if os.path.isfile(p)),None)
 items=ET.parse(version_path).getroot().findall('Item')
 name='TBOX_Software_Version_orig' if any(x.get('name')=='TBOX_Software_Version_orig' for x in items) else 'TBOX_Software_Version'
 versions=[x.get('value') for x in items if x.get('name')==name]
 name='OEM_Software_Version_orig' if any(x.get('name')=='OEM_Software_Version_orig' for x in items) else 'OEM_Software_Version'
 oem=[x.get('value','') for x in items if x.get('name')==name]
 if len(oem)!=1 or len(versions)!=1 or not versions[0] or {'H97X':'2.0.7','H97C':'2.2.2'}.get(oem[0][:4])!=versions[0]:raise ValueError('I103')
 profile=json.loads(read('/data/vi-remote/bin/sms-prebuilt.json').decode())[versions[0]]
 if os.path.basename(target)!=profile['target']:raise ValueError('I132')
 result=read('/data/vi-remote/bin/'+profile['file'])
 if digest(result)!=profile['sha256']:raise ValueError('I102')
 changed=result!=source
 if changed:
  # The previous live overlay (including antenna patch) is preserved underneath.
  backup=BASE+'/'+os.path.basename(target)+'.old'
  if not os.path.exists(backup):write(backup,source,0o700)
  write(BASE+'/prepared-rild',result,0o700)
  subprocess.check_call(['mount','--bind',BASE+'/prepared-rild',target])
  try:write(BASE+'/mount.json',json.dumps({'target':target,'patched':digest(result),'underlying':digest(source),'boot':read('/proc/sys/kernel/random/boot_id').decode().strip()}).encode())
  except Exception:subprocess.call(['umount','-l',target]);raise
  restart(os.path.basename(target))
 for _ in range(20):
  if running_expected(target,digest(result)) and compatible():print('DONE: OEM SMS Unicode interface ready');return
  time.sleep(1)
 if changed:restore()
 raise ValueError('OEM SMS interface failed; new overlay rolled back')
def antenna_hooks(root='/usr/local/lib/TBox-antenna'):
 # Preserve installed APN/customization files. Only add lifecycle hooks at exact
 # known anchors, with backups; update checksums for the two changed scripts.
 if not os.path.isfile(root+'/connect.sh'):return
 updates={}
 for name in ('connect.sh','rollback.sh'):
  text=read(root+'/'+name).decode()
  if '# VI Remote SMS lifecycle' in text:
   migrated=text.replace('/usr/bin/python /data/vi-remote/bin/sms-runtime.py','/data/vi-remote/bin/r5 r03')
   if migrated!=text:updates[name]=migrated.encode()
   continue
  anchor='. "$BASE/common.sh"\n'
  if text.count(anchor)!=1:raise ValueError('Unknown antenna lifecycle; cannot safely integrate SMS')
  hook='# VI Remote SMS lifecycle\nif [ -f /data/vi-remote/sms-runtime/mount.json ]; then /data/vi-remote/bin/r5 r03 --restore || exit 1; fi\n'
  text=text.replace(anchor,anchor+hook)
  if name=='connect.sh':text+='\nif [ -f /data/vi-remote/sms-enabled ]; then /data/vi-remote/bin/r5 r03 || exit 1; fi\n'
  updates[name]=text.encode()
 for name,content in updates.items():
  backup=root+'/'+name+'.before-vi-sms'
  if not os.path.exists(backup):write(backup,read(root+'/'+name),0o700)
  write(root+'/'+name,content,0o755)
 manifest=root+'/SHA256SUMS'
 if updates and os.path.isfile(manifest):
  lines=read(manifest).decode().splitlines();out=[]
  for line in lines:
   parts=line.split()
   if len(parts)==2 and parts[1].lstrip('./') in updates:
    name=parts[1].lstrip('./');line=digest(updates[name])+'  '+parts[1]
   out.append(line)
  write(manifest,('\n'.join(out)+'\n').encode())
if __name__=='__main__':
 try:
  lock=open('/run/vi-remote-sms.lock','w');fcntl.flock(lock,fcntl.LOCK_EX)
  if len(sys.argv)>1 and sys.argv[1]=='--antenna-hooks':antenna_hooks()
  elif len(sys.argv)>1 and sys.argv[1]=='--restore':restore()
  else:prepare()
 except Exception as e:print('ERROR: SMS preparation:',str(e));sys.exit(1)
