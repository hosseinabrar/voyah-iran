import gzip
import base64,hashlib,json,os,re,shlex,threading,time,uuid,subprocess,xml.etree.ElementTree as ET
from .common import ROOT, Stop, require, sha, save_json, parse_mtd,target_plan
from .adb import Adb
from .backup import Backup
D='/mnt/ota/vi-c-flash'
# Preserve opaque OEM identity/calibration stores; exclude firmware and user data.
IDENTITY=('nvdata','protect','nvram','protect_b','secdata','rawpersist')

PYTHON_SHA='962c349c46129e0ec7a8f70599f5e78708e0d265b86f17879c52de2323e5b038'
PYTHON_CMD='env LD_LIBRARY_PATH=/run/vi-flash-python/usr/lib64:/mnt/hirain_app/usr/lib PYTHONHOME=/run/vi-flash-python/usr /run/vi-flash-python/usr/bin/python2.7'

def device_identity(a):
    cid=a.shell('cat /sys/block/mmcblk0/device/cid',log=False).strip().lower()
    require(re.fullmatch(r'[0-9a-f]{32}',cid) is not None and int(cid,16)!=0,'No stable eMMC identity')
    return 'emmc:'+cid

def prepare_python(a,upload=False,stage=D):
    if upload:
        runtime=ROOT/'tools/python-runtime.tar.gz'
        require(runtime.is_file() and sha(runtime)==PYTHON_SHA,'Python runtime missing or damaged')
        a.push(runtime,stage+'/python-runtime.tar.gz')
    require(a.shell('sha256sum '+stage+'/python-runtime.tar.gz',log=False).split()[0]==PYTHON_SHA,'Device Python runtime mismatch')
    a.shell('mkdir -p /run/vi-flash-python; tar -xzf '+stage+'/python-runtime.tar.gz -C /run/vi-flash-python',log=False)
    a.shell(PYTHON_CMD+' -c '+shlex.quote('import ctypes,json,hashlib,threading'),log=False)

def firmware_identity(raw):
    root=ET.fromstring(raw);result=[]
    for key in ('OEM_Software_Version','TBOX_Software_Version'):
        name=key+'_orig' if any(x.get('name')==key+'_orig' for x in root.findall('Item')) else key
        values=[x.get('value') for x in root.findall('Item') if x.get('name')==name]
        require(len(values)==1 and bool(values[0]),'Invalid original firmware identity')
        result.append(values[0])
    return tuple(result)

def key_from_xml(paths):
    found=[]
    for path in set(paths):
        local=[]
        for el in ET.parse(path).iter():
            if el.get('name')=='Securitykey':
                b=base64.b64decode((el.text or '').strip(),validate=True)
                if len(b)==16 and any(b):local.append(b)
        require(len(set(local))<=1,'Conflicting BCM keys within local backup')
        if local:found.append(local[0])
    require(len(found)>=2 and len(set(found))==1,'No consistent device-local BCM key backups; refusing flash')
    return found[0]

def validate_bcm_backup(path):
    require(path.is_file(),'BCM backup is missing; no flash allowed')
    key=path.read_bytes()
    require(len(key)==16 and any(key) and key!=b'\xff'*16,
            'BCM backup is invalid; no flash allowed')
    return key

def wait_bcm_ready(a,log,timeout=60):
    deadline=time.monotonic()+timeout
    while True:
        try:
            output=a.shell(PYTHON_CMD+' '+D+'/key.py probe',timeout=15,log=False)
            rows=[line[10:] for line in output.splitlines() if line.startswith('VI_RESULT ')]
            if len(rows)==1 and json.loads(rows[0]).get('status')=='ready':return
        except (Stop,ValueError,subprocess.TimeoutExpired):pass
        require(time.monotonic()<deadline,'BCM service not ready after boot; no key write')
        log.say('Waiting for OEM BCM read service; no write attempted')
        time.sleep(2)

def restore_bcm(a,original,log):
    expected=validate_bcm_backup(original)
    require(a.shell('sha256sum '+D+'/key.private.bin',log=False).split()[0]==sha(original),
            'BCM restore payload mismatch; no key write')
    wait_bcm_ready(a,log)
    output=a.shell(PYTHON_CMD+' '+D+'/key.py restore',timeout=25)
    results=[line[len('VI_RESULT '):] for line in output.splitlines() if line.startswith('VI_RESULT ')]
    require(len(results)==1 and json.loads(results[0]).get('status')=='ready',
            'BCM restore did not confirm success')
    # Separate process and fresh DID read, not only the write acknowledgement.
    a.shell(PYTHON_CMD+' '+D+'/key.py read',timeout=20)
    current=log.path/'bcm-readback.private.bin'
    try:
        a.pull(D+'/key.private.bin',current)
        require(current.read_bytes()==expected,'BCM independent readback mismatch')
    finally:current.unlink(missing_ok=True)
    log.say('BCM key independently verified against original backup')

def job_script(plan,active,boot):
    # Never select boot bank here. Host authorizes activation only after verification.
    lines=['#!/bin/sh','set -eu','umask 077','cd '+D,"test ! -e WRITE_STARTED",'touch WRITE_STARTED',
      "trap 'r=$?; echo $r >job-exit; exit $r' EXIT",
      '(while :; do date +%s >/run/vi-c-flash-guard/lease;sleep 10;done) &','lease=$!',
      "trap 'r=$?; kill $lease 2>/dev/null || true; echo $r >job-exit; exit $r' EXIT"]
    def check():return ["test \"$(cat /proc/sys/kernel/random/boot_id)\" = "+shlex.quote(boot),
      'test "$(cat /sys/class/ubi/ubi0/mtd_num)" = '+str(active),
      'sh '+D+'/hold.sh check',
      'test "$(( $(date +%s) - $(cat /run/vi-c-flash-guard/heartbeat) ))" -lt 25']
    for x in plan:
        lines+=['test "$(sha256sum images/'+x['file']+' | cut -d " " -f 1)" = '+x['sha256']]
    for x in plan:
        lines+=check()+['echo WRITE_'+x['target'],
        'mtdimg --flash '+x['target']+' images/'+x['file']+' -s 1',
        'mtdimg -n '+str(x['size'])+' --read '+x['target']+' readback.bin',
        'test "$(sha256sum readback.bin | cut -d " " -f 1)" = '+x['sha256'],
        'echo VERIFIED_'+x['target'],'sync']
    lines+=check()+['rm readback.bin','touch ALL_14_VERIFIED','echo ALL_14_VERIFIED_NO_SLOT_CHANGE']
    return '\n'.join(lines)+'\n'

def launch_job_command():
    # Outer shell records failures before the job's own EXIT trap is installed
    # (syntax/line-ending/missing script errors included).
    wrapper='sh '+D+'/flash-job.sh; r=$?; echo "$r" >'+D+'/job-exit; exit "$r"'
    return 'nohup setsid sh -c '+shlex.quote(wrapper)+' >'+D+'/flash.log 2>&1 </dev/null & echo $! >'+D+'/job.pid; sleep 1'

def wait_for_job(a,log,boot,timeout=1200):
    deadline=time.monotonic()+timeout;last=None
    while time.monotonic()<deadline:
        time.sleep(3)
        require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==boot,'Reboot during write; original boot slot retained')
        tail=a.shell('tail -n 12 '+D+'/flash.log',log=False)
        if tail!=last:
            if tail:log.say('MPU progress:\n'+tail)
            last=tail
        done=a.shell('if test -f '+D+'/job-exit; then cat '+D+'/job-exit; elif kill -0 $(cat '+D+'/job.pid) 2>/dev/null; then echo running; else echo missing; fi',log=False)
        if done!='running':
            require(done=='0','Flash/readback failed (status '+done+'); old bank retained. Last device output:\n'+tail)
            return
    raise Stop('Flash status timeout; do not retry or remove power while job is active')

EOL_NAME='eol-f010'
ERASED_EOL=b'\xff'*8

def read_eol(a,helper=D+'/key.py',timeout=60):
    # A new VNS session for each read. Never use sysService or the XML cache.
    deadline=time.monotonic()+timeout
    while True:
        try:
            output=a.shell(PYTHON_CMD+' '+helper+' eol-read',timeout=15,log=False)
            rows=[json.loads(line[10:]) for line in output.splitlines() if line.startswith('VI_RESULT ')]
        except (Stop,ValueError,subprocess.TimeoutExpired):
            rows=[]
        if len(rows)==1 and isinstance(rows[0],dict) and rows[0].get('status')=='ready':
            data=rows[0].get('eol')
            require(isinstance(data,list) and len(data)==8 and all(type(n) is int and 0<=n<=255 for n in data),
                    'Invalid MCU F010 response')
            return bytes(data)
        require(time.monotonic()<deadline,'MCU F010 read unavailable; no automatic write')
        time.sleep(2)

def saved_eol(store):
    require(store.existing(EOL_NAME),'Original F010 backup missing')
    with gzip.open(store.folder/(EOL_NAME+'.private.gz'),'rb') as f:
        data=f.read(9)
    require(len(data)==8 and any(data) and data!=ERASED_EOL,'Invalid F010 backup')
    return data

def backup_eol(store,current):
    require(len(current)==8 and any(current),'Empty or invalid F010; refusing flash')
    if EOL_NAME not in store.data['files']:
        require(current!=ERASED_EOL,'F010 erased and no original backup for this device; refusing flash')
        store.bytes(EOL_NAME,current)
    original=saved_eol(store)
    require(current in (original,ERASED_EOL),'F010 differs from original backup; refusing flash')
    return original

def backup_before_mcu(log):
    a=Adb(log);a.choose()
    require(a.shell('id -u',log=False)=='0' and a.shell('uname -m',log=False)=='aarch64','Root TBox USB required')
    identity=device_identity(a)
    store=Backup(log.backup_path/'mpu',identity=identity)
    stage='/run/vi-eol-'+uuid.uuid4().hex
    a.shell('mkdir -m 700 '+stage,log=False)
    try:
        prepare_python(a,upload=True,stage=stage)
        a.push(ROOT/'device/key.py',stage+'/key.py')
        current=read_eol(a,stage+'/key.py')
        require(device_identity(a)==identity,'Device changed during backup')
        backup_eol(store,current)
        log.phase('eol-backup-verified')
    finally:
        a.shell('rm -rf '+stage,log=False)

def restore_eol(a,store,expected,log):
    require(saved_eol(store)==expected,'F010 backup changed')
    current=read_eol(a)
    if current==expected:
        log.say('MCU F010 retained; no write needed')
        return
    require(current==ERASED_EOL,'Unexpected non-erased MCU F010; refusing overwrite')
    remote=D+'/eol.private.bin'
    tmp=log.path/'eol-restore.private.bin'
    try:
        tmp.write_bytes(expected)
        a.push(tmp,remote)
        require(a.shell('chmod 600 '+remote+'; sha256sum '+remote,log=False).split()[0]==hashlib.sha256(expected).hexdigest(),
                'F010 restore payload mismatch')
        # One submission only. The device helper rechecks erased state before writing.
        output=a.shell(PYTHON_CMD+' '+D+'/key.py eol-restore',timeout=25)
        rows=[json.loads(line[10:]) for line in output.splitlines() if line.startswith('VI_RESULT ')]
        require(len(rows)==1 and rows[0].get('status')=='ready','F010 restore not confirmed')
        require(read_eol(a)==expected,'Independent MCU F010 readback mismatch')
    finally:
        tmp.unlink(missing_ok=True)
        a.shell('rm -f '+remote+'; sync',log=False)

def verify_eol_reboot(a,old,identity,nonce,target,expected,log):
    log.phase('reboot-to-verify-eol')
    require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==old,'Unexpected reboot before verification')
    try:a.shell('sync; reboot',timeout=5,log=False)
    except (Stop,subprocess.TimeoutExpired):pass
    new=a.wait_new_boot(old)
    require(new and new!=old and device_identity(a)==identity and
            a.shell('cat '+D+'/device-nonce',log=False)==nonce,'F010 verification boot or device mismatch')
    require(int(a.shell('cat /sys/class/ubi/ubi0/mtd_num',log=False))==(37 if target else 33),'Wrong verification bank')
    require(firmware_identity(a.shell('cat /mnt/hirain_app/usr/etc/software_versions.xml',log=False))==
            ('H97C3630812BP','2.2.2'),'Wrong verification firmware')
    prepare_python(a)
    log.phase('verify-eol-after-reboot')
    require(read_eol(a)==expected,'F010 did not persist across reboot; no automatic retry')
    require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==new,'Reboot during F010 verification')
    return new

def flash(log,manifest,folder):
    a=Adb(log);a.choose();require(a.shell('id -u',log=False)=='0','Root required')
    require(a.shell('uname -m',log=False)=='aarch64','Not an audited TBox')
    versions=a.shell('cat /mnt/hirain_app/usr/etc/software_versions.xml 2>/dev/null || cat /mnt/hirain_app/etc/software_versions.xml',log=False)
    oem,software=firmware_identity(versions)
    require((oem.startswith('H97X') and software=='2.0.7') or (oem.startswith('H97C') and software=='2.2.2'),'Only audited X 2.0.7 / C 2.2.2 supported')
    (log.path/'version-before.txt').write_text(versions)
    raw=a.shell('cat /proc/mtd',log=False);layout=parse_mtd(raw)
    active=int(a.shell('cat /sys/class/ubi/ubi0/mtd_num',log=False));target,plan=target_plan(layout,active,manifest['mpu'])
    attached={int(n) for n in a.shell('for f in /sys/class/ubi/ubi*/mtd_num; do cat "$f";done',log=False).split()}
    require(not attached.intersection({layout[x['target']]['index'] for x in plan}),'Target bank is attached to UBI; no live-volume flash allowed')
    hardware_identity=device_identity(a)
    boot=a.shell('cat /proc/sys/kernel/random/boot_id',log=False)
    fota=a.shell('fotainfo --get-all',log=False)
    require(re.search(r'activeslot:\s*'+str(0 if active==33 else 1)+r'\b',fota) is not None,'FOTA active slot disagrees with running root')
    require('FOTA TYPE:NULL (0)' in fota and re.search(r'swcount:\s*0\b',fota),'Pending OEM upgrade/switch; finish it before bench conversion')
    a.shell('test -z "$(pidof mtdimg || true)"',log=False)
    (log.path/'fota-before.txt').write_text(fota)
    log.phase('preflight-mpu',active_root=active,target_slot=target,boot_id=boot)
    (log.path/'mtd.txt').write_text(raw)
    require(a.shell('command -v mtdimg; command -v fotainfo; command -v setsid; command -v tar',log=False),'Required OEM tools unavailable')
    # Existing uncompleted write is evidence, never erase it on a second click.
    # Fail before copying if OTA staging cannot fit all images plus largest readback.
    # X calls the same eMMC p7 volume hirain_extdata; C mounts it at ota.
    # Bind only for this boot, so the verified payload/key survive the bank switch.
    ota_mount=a.shell("awk '$2==\"/mnt/ota\" {print $1}' /proc/mounts",log=False)
    if not ota_mount and oem.startswith('H97X'):
        source=a.shell("awk '$2==\"/mnt/hirain_extdata\" {print $1}' /proc/mounts",log=False)
        require(source=='/dev/mmcblk0p7','Unexpected X staging volume; no mount performed')
        a.shell('mount --bind /mnt/hirain_extdata /mnt/ota',log=False)
        require(a.shell("awk '$2==\"/mnt/ota\" {print $1}' /proc/mounts",log=False)=='/dev/mmcblk0p7','Staging mount not confirmed')
    free=int(a.shell("df -Pk /mnt/ota | tail -n 1 | awk '{print $4}'",log=False))*1024
    require(free>sum(x['size'] for x in plan)+max(x['size'] for x in plan)+32*1024*1024,'Insufficient OTA staging space')
    a.shell('set -e; test ! -e '+D+'/WRITE_STARTED; test ! -e '+D+'/host-lock; mkdir -p '+D+'/images; mkdir '+D+'/host-lock; chmod 700 '+D,log=False)
    nonce=uuid.uuid4().hex
    a.shell('printf %s '+shlex.quote(nonce)+' >'+D+'/device-nonce',log=False)
    log.phase('staging-ready',device_identity=hardware_identity,device_nonce=nonce)
    guard=False;writer=False;activated=False;stop=threading.Event();errors=[];lease=None
    try:
        for name in ['hold.sh','heartbeat.py','key.py']:a.push(ROOT/'device'/name,D+'/'+name)
        prepare_python(a,upload=True)
        a.shell('mkdir -p /run/vi-flash-tools',log=False)
        a.push(ROOT/'tools/guard-check','/run/vi-flash-tools/guard-check');a.shell('chmod 700 /run/vi-flash-tools/guard-check',log=False)
        a.shell('sh '+D+'/hold.sh start');guard=True
        def renew():
            while not stop.wait(10):
                try:a.shell('date +%s >/run/vi-c-flash-guard/lease',log=False,timeout=8)
                except Exception as e:errors.append(str(e));return
        lease=threading.Thread(target=renew,daemon=True);lease.start()
        # Observe fresh MCU receipts only, never accept an old log entry.
        message_log='/mnt/hirain_extdata/messages' if oem.startswith('H97C') else '/mnt/hirain_extdata/logs/messages'
        a.shell('test -f '+message_log+'; nohup setsid tail -n 0 -F '+message_log+' >'+D+'/mcu-live.log 2>&1 </dev/null & echo $! >'+D+'/tail.pid; sleep 1; kill -0 $(cat '+D+'/tail.pid)',log=False)
        a.shell('nohup setsid '+PYTHON_CMD+' '+D+'/heartbeat.py >'+D+'/heartbeat.log 2>&1 </dev/null & echo $! >'+D+'/heartbeat.pid; sleep 1; kill -0 $(cat '+D+'/heartbeat.pid)',log=False)
        # Session initialization and the first MCU receipt may take several seconds.
        ready=False
        for attempt in range(12):
            time.sleep(5)
            require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==boot,'Reboot while starting guard')
            try:
                a.shell('sh '+D+'/hold.sh check',log=False)
                a.shell('test -f /run/vi-c-flash-guard/heartbeat',log=False)
                ready=True;break
            except Stop:pass
        require(ready,'Guard/MCU heartbeat did not become ready; no flash')
        # Raw ECC-corrected identity snapshots, not OOB clones. No raw NVM writes.
        log.phase('backup-device-parameters')
        backup=log.backup_path/'mpu'
        store=Backup(backup,identity=hardware_identity)
        log.phase('backup-eol-f010')
        eol=backup_eol(store,read_eol(a))
        for name in IDENTITY:
            require(name in layout,'Missing identity partition '+name)
            if store.existing(name):continue
            x=layout[name];tmp=backup/(name+'.partial')
            try:
                a.pull('/dev/mtd'+str(x['index']),tmp)
                require(tmp.stat().st_size==x['size'],'Incomplete backup '+name)
                remote_hash=a.shell('sha256sum /dev/mtd'+str(x['index']),log=False).split()[0]
                require(sha(tmp)==remote_hash,'Live partition changed or backup corrupt: '+name+'; no write allowed')
                store.file(name,tmp)
            finally:tmp.unlink(missing_ok=True)
        log.state['backup']=str(backup.relative_to(ROOT));log.phase('backup-bcm-key')
        # Refresh the live key; a stale /mnt/ota file is never accepted.
        a.shell('rm -f '+D+'/key.private.bin',log=False)
        live=False
        try:
            a.shell(PYTHON_CMD+' '+D+'/key.py read',timeout=20)
            tmp=log.path/'key.private.bin';a.pull(D+'/key.private.bin',tmp)
            data=tmp.read_bytes();live=len(data)==16 and any(data)
        except Exception:live=False
        if not live:
            files=a.shell("find /mnt/hirain_data -type f -name 'runtime.*.xml'",log=False).splitlines()
            require(2<=len(files)<=20,'No bounded local key backup set')
            paths=[]
            for i,path in enumerate(files):
                require(path.startswith('/mnt/hirain_data/') and re.fullmatch(r'[/a-zA-Z0-9_.-]+',path),'Invalid backup path')
                dst=log.path/('runtime-%s.private.xml'%i);a.pull(path,dst);paths.append(dst)
            try:data=key_from_xml(paths)
            finally:
                for path in paths:path.unlink(missing_ok=True)
            tmp=log.path/'key.private.bin';tmp.write_bytes(data);log.say('BCM key sourced from matching backups on this same device')
        original=backup/'bcm.private.bin'
        if original.exists():require(original.read_bytes()==data,'BCM backup conflict; no write')
        else:original.write_bytes(data);original.chmod(0o600)
        tmp.unlink(missing_ok=True)
        require(validate_bcm_backup(original)==data,'BCM backup readback mismatch')
        require(not errors,'Guard lost during backup')
        log.phase('transfer-images')
        for x in plan:a.push(folder/x['file'],D+'/images/'+x['file'])
        job=log.path/'flash-job.sh';job.write_bytes(job_script(plan,active,boot).encode('utf-8'));a.push(job,D+'/flash-job.sh')
        require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==boot,'Reboot before write')
        a.shell('rm -f '+D+'/job-exit '+D+'/ALL_14_VERIFIED',log=False)
        validate_bcm_backup(original)
        require(saved_eol(store)==eol,'Original F010 backup changed before flash')
        log.phase('writing-inactive-bank');writer=True
        a.shell(launch_job_command(),log=False)
        wait_for_job(a,log,boot)
        a.pull(D+'/flash.log',log.path/'flash.log')
        a.shell('test -f '+D+'/ALL_14_VERIFIED',log=False)
        validate_bcm_backup(original)
        a.push(original,D+'/key.private.bin');a.shell('chmod 600 '+D+'/key.private.bin',log=False)
        require(a.shell('sha256sum '+D+'/key.private.bin',log=False).split()[0]==sha(original),'BCM restore payload mismatch; boot switch refused')
        require(device_identity(a)==hardware_identity,'Identity changed; boot switch refused')
        a.pull(D+'/mcu-live.log',log.path/'mcu-live.private.log')
        a.pull('/run/vi-c-flash-guard/log',log.path/'guard.log')
        log.phase('select-verified-bank')
        a.shell('test -f '+D+'/ALL_14_VERIFIED; fotainfo -s 0 && fotainfo -t 0 && fotainfo -w 0 && fotainfo -f '+str(target)+' && sync && fotainfo --get-all')
        state=a.shell('fotainfo --get-all',log=False)
        require(re.search(r'activeslot:\s*'+str(target)+r'\b',state) is not None,'Boot slot write not confirmed')
        activated=True;log.phase('reboot-to-c')
        try:a.shell('reboot',timeout=5,log=False)
        except Exception:pass
        stop.set();new=a.wait_new_boot(boot)
        require(a.shell('cat '+D+'/device-nonce',log=False)==nonce,'Different device after reconnect; no key write')
        require(int(a.shell('cat /sys/class/ubi/ubi0/mtd_num',log=False))==(37 if target else 33),'Wrong bank booted')
        version=a.shell('cat /mnt/hirain_app/usr/etc/software_versions.xml',log=False)
        require(firmware_identity(version)==('H97C3630812BP','2.2.2'),'Official C identity not confirmed')
        (log.path/'version-after.txt').write_text(version)
        require(device_identity(a)==hardware_identity,'Device identity mismatch after reboot; no key write')
        prepare_python(a)
        log.phase('verify-or-restore-bcm')
        # Timeout means unavailable, NOT an erased key. Only explicit all-zero
        # successful DID response allows a single write of this device's backup.
        restore_bcm(a,original,log)
        fota_check=a.shell('fotainfo --get-all',log=False)
        require('FOTA STAT:SUCCEED (0)' in fota_check and re.search(r'swcount:\s*0\b',fota_check),
                'First boot FOTA state not clean; no EOL write or verification reboot')
        log.phase('verify-or-restore-eol')
        restore_eol(a,store,eol,log)
        new=verify_eol_reboot(a,new,hardware_identity,nonce,target,eol,log)
        a.shell('rm -f '+D+'/key.private.bin '+D+'/key-before-restore.private.bin '+D+'/config.private.tgz; sync',log=False)
        fota_after=a.shell('fotainfo --get-all',log=False)
        (log.path/'fota-after.txt').write_text(fota_after)
        require('FOTA STAT:SUCCEED (0)' in fota_after and re.search(r'swcount:\s*0\b',fota_after),'Post-boot FOTA state not clean')
        a.shell('rm -f '+D+'/WRITE_STARTED '+D+'/ALL_14_VERIFIED '+D+'/job-exit; rm -f '+D+'/images/*; sync',log=False)
        log.phase('success',boot_id_after=new)
    finally:
        stop.set()
        if lease:lease.join(timeout=10)
        try:
            a.pull(D+'/heartbeat.log',log.path/'heartbeat.log')
            a.pull(D+'/flash.log',log.path/'flash.log')
        except Exception:pass
        if not writer:
            try:a.shell('rm -f '+D+'/key.private.bin '+D+'/key-before-restore.private.bin '+D+'/config.private.tgz',log=False)
            except Exception:pass
        # A detached writer owns the guard lease; don't tear it down mid-write.
        if not writer or log.state['status']=='success':
            try:
                same_boot=a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==boot
                if same_boot and guard:
                    a.shell('for f in '+D+'/heartbeat.pid '+D+'/tail.pid; do test ! -f "$f" || kill "$(cat "$f")" 2>/dev/null || true;done; sh '+D+'/hold.sh stop',log=False)
                a.shell('rm -f '+D+'/heartbeat.pid '+D+'/tail.pid; rmdir '+D+'/host-lock',log=False)
            except Exception:pass
