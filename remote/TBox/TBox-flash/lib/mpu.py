import base64,hashlib,json,os,re,shlex,threading,time,uuid,xml.etree.ElementTree as ET
from .common import ROOT, Stop, require, sha, save_json, parse_mtd,target_plan
from .adb import Adb
from .backup import Backup
D='/mnt/ota/vi-c-flash'
# Preserve opaque OEM identity/calibration stores; exclude firmware and user data.
IDENTITY=('nvdata','protect','nvram','protect_b','secdata','rawpersist')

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
    boot=a.shell('cat /proc/sys/kernel/random/boot_id',log=False)
    fota=a.shell('fotainfo --get-all',log=False)
    require(re.search(r'activeslot:\s*'+str(0 if active==33 else 1)+r'\b',fota) is not None,'FOTA active slot disagrees with running root')
    require('FOTA TYPE:NULL (0)' in fota and re.search(r'swcount:\s*0\b',fota),'Pending OEM upgrade/switch; finish it before bench conversion')
    a.shell('test -z "$(pidof mtdimg || true)"',log=False)
    (log.path/'fota-before.txt').write_text(fota)
    log.phase('preflight-mpu',active_root=active,target_slot=target,boot_id=boot)
    (log.path/'mtd.txt').write_text(raw)
    require(a.shell('command -v python; command -v mtdimg; command -v fotainfo',log=False),'Required OEM tools unavailable')
    # Existing uncompleted write is evidence, never erase it on a second click.
    # Fail before copying if OTA staging cannot fit all images plus largest readback.
    free=int(a.shell("df -Pk /mnt/ota | tail -n 1 | awk '{print $4}'",log=False))*1024
    require(free>sum(x['size'] for x in plan)+max(x['size'] for x in plan)+32*1024*1024,'Insufficient OTA staging space')
    a.shell('set -e; test ! -e '+D+'/WRITE_STARTED; test ! -e '+D+'/host-lock; mkdir -p '+D+'/images; mkdir '+D+'/host-lock; chmod 700 '+D,log=False)
    nonce=uuid.uuid4().hex
    a.shell('printf %s '+shlex.quote(nonce)+' >'+D+'/device-nonce',log=False)
    guard=False;writer=False;activated=False;stop=threading.Event();errors=[];lease=None
    try:
        for name in ['hold.sh','heartbeat.py','key.py']:a.push(ROOT/'device'/name,D+'/'+name)
        a.push(ROOT/'tools/guard-check',D+'/guard-check');a.shell('chmod 700 '+D+'/guard-check',log=False)
        a.shell('sh '+D+'/hold.sh start');guard=True
        def renew():
            while not stop.wait(10):
                try:a.shell('date +%s >/run/vi-c-flash-guard/lease',log=False,timeout=8)
                except Exception as e:errors.append(str(e));return
        lease=threading.Thread(target=renew,daemon=True);lease.start()
        # Observe fresh MCU receipts only, never accept an old log entry.
        a.shell('test -f /mnt/hirain_extdata/logs/messages; nohup tail -n 0 -F /mnt/hirain_extdata/logs/messages >'+D+'/mcu-live.log 2>&1 </dev/null & echo $! >'+D+'/tail.pid',log=False)
        a.shell('nohup python -E '+D+'/heartbeat.py >'+D+'/heartbeat.log 2>&1 </dev/null & echo $! >'+D+'/heartbeat.pid',log=False)
        log.phase('stability-check-330-seconds')
        previous=0
        for i in range(33):
            time.sleep(10);require(not errors,'Guard lease failed')
            require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==boot,'TBox rebooted; no write allowed')
            a.shell('sh '+D+'/hold.sh check',log=False)
            a.shell('test "$(( $(date +%s) - $(cat /run/vi-c-flash-guard/heartbeat) ))" -lt 25',log=False)
            count=int(a.shell("grep -c 'MCU received  Linux Heart' "+D+'/mcu-live.log || true',log=False))
            if i>=2:require(count>0,'No MCU heartbeat receipt; mismatched MCU/MPU or logging unavailable; no flash')
            previous=count
            if i%3==0:log.say('Stable %ss / 330s; MCU receipts %s'%((i+1)*10,count))
        # Raw ECC-corrected identity snapshots, not OOB clones. No raw NVM writes.
        log.phase('backup-device-parameters')
        fingerprint=a.shell('sha256sum /dev/mtd'+str(layout['protect']['index']),log=False).split()[0]
        backup=log.backup_path/'mpu'
        store=Backup(backup,identity=fingerprint)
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
            a.shell('python -E '+D+'/key.py read',timeout=20)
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
        require(not errors,'Guard lost during backup')
        log.phase('transfer-images')
        for x in plan:a.push(folder/x['file'],D+'/images/'+x['file'])
        job=log.path/'flash-job.sh';job.write_text(job_script(plan,active,boot));a.push(job,D+'/flash-job.sh')
        require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==boot,'Reboot before write')
        a.shell('rm -f '+D+'/job-exit '+D+'/ALL_14_VERIFIED',log=False)
        log.phase('writing-inactive-bank');writer=True
        a.shell('nohup sh '+D+'/flash-job.sh >'+D+'/flash.log 2>&1 </dev/null &',log=False)
        deadline=time.monotonic()+1200
        while time.monotonic()<deadline:
            time.sleep(3)
            require(a.shell('cat /proc/sys/kernel/random/boot_id',log=False)==boot,'Reboot during write; original boot slot retained')
            done=a.shell('if test -f '+D+'/job-exit; then cat '+D+'/job-exit; else echo running;fi',log=False)
            if done!='running':require(done=='0','Flash/readback failed; old bank retained');break
        else:raise Stop('Flash status timeout; do not retry or remove power while job is active')
        a.pull(D+'/flash.log',log.path/'flash.log')
        a.shell('test -f '+D+'/ALL_14_VERIFIED',log=False)
        a.push(original,D+'/key.private.bin');a.shell('chmod 600 '+D+'/key.private.bin',log=False)
        require(a.shell('sha256sum /dev/mtd'+str(layout['protect']['index']),log=False).split()[0]==fingerprint,'Identity changed; boot switch refused')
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
        require(a.shell('sha256sum /dev/mtd'+str(layout['protect']['index']),log=False).split()[0]==fingerprint,'Device identity mismatch after reboot; no key write')
        log.phase('verify-or-restore-bcm')
        # Timeout means unavailable, NOT an erased key. Only explicit all-zero
        # successful DID response allows a single write of this device's backup.
        a.shell('python -E '+D+'/key.py restore',timeout=25)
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
