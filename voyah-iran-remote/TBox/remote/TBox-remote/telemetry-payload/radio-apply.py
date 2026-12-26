#!/usr/bin/env python
"""Apply signed, prepared radio files. No MCU/NVRAM or runtime binary patches."""
from __future__ import print_function
import xml.etree.ElementTree as ET
import hashlib, json, os, re, shutil, subprocess, sys, tarfile

BASE='/data/vi-remote/radio'
def run(args):
    subprocess.check_call(args, stdout=sys.stdout, stderr=sys.stderr)
def digest(path):
    h=hashlib.sha256()
    with open(path,'rb') as f:
        while True:
            b=f.read(1024*1024)
            if not b:break
            h.update(b)
    return h.hexdigest()
def replace(src,dst):
    if os.path.islink(dst) or os.path.islink(dst+'.old'):raise ValueError('I311')
    if os.path.exists(dst) and not os.path.exists(dst+'.old'):shutil.copyfile(dst,dst+'.old')
    shutil.copyfile(src,dst+'.new');os.chmod(dst+'.new',0o700);os.rename(dst+'.new',dst)
def partitions(text,active):
    rows={m.group(3):(m.group(1),int(m.group(2),16)) for m in re.finditer(r'mtd(\d+):\s+([0-9a-f]+)\s+[0-9a-f]+\s+"([^"]+)"',text)}
    system=[name for name,value in rows.items() if value[0]==active.strip()]
    if system==['system']:suffix=''
    elif system==['system_b']:suffix='_b'
    else:raise ValueError('I312')
    result=[]
    for name in ('md1img','md1dsp'):
        actual=name+suffix
        if actual not in rows:raise ValueError('I312')
        result.append((name,actual,rows[actual][1]))
    return result

def main(stage,version):
    path=next((p for p in ['/mnt/hirain_app/usr/etc/software_versions.xml','/mnt/hirain_app/etc/software_versions.xml'] if os.path.isfile(p)),None)
    items=ET.parse(path).getroot().findall('Item')
    def original(key):
        if any(x.get('name')==key+'_orig' for x in items):key+='_orig'
        values=[x.get('value') for x in items if x.get('name')==key]
        if len(values)!=1 or not values[0]:raise ValueError('I103')
        return values[0]
    family=original('OEM_Software_Version')[:4]
    if version!=original('TBOX_Software_Version') or {'H97X':'2.0.7','H97C':'2.2.2'}.get(family)!=version:raise ValueError('I103')
    if not os.path.isdir(BASE):os.makedirs(BASE,0o700)
    unpack=BASE+'/prepared'
    if os.path.isdir(unpack):shutil.rmtree(unpack)
    os.makedirs(unpack,0o700)
    with tarfile.open(stage+'/radio-prebuilt.tar.gz','r:gz') as tar:
        for item in tar.getmembers():
            if not item.isfile() or item.name.startswith('/') or '..' in item.name.split('/'):raise ValueError('I102')
        tar.extractall(unpack)
    if family=='H97X':
        target='/usr/local/lib/TBox-antenna'
        if not os.path.isdir(target):os.makedirs(target,0o700)
        source=unpack+'/2.0.7'
        run(['/bin/sh',source+'/preflight.sh'])
        for name in os.listdir(source):replace(source+'/'+name,target+'/'+name)
        profile='/home/root/.profile'
        if not os.path.isfile(profile):open(profile,'a').close()
        text=open(profile).read()
        if '# TBox-antenna boot hook' not in text:
            if not os.path.exists(profile+'.old'):shutil.copyfile(profile,profile+'.old')
            with open(profile,'a') as f:f.write('\n# TBox-antenna boot hook\ncase "$(tty 2>/dev/null)" in\n /dev/ttyS0|/dev/ttyGS1) /bin/sh /usr/local/lib/TBox-antenna/bootstrap.sh >/tmp/TBox-antenna-bootstrap.log 2>&1 ;;\nesac\n')
        open(target+'/enabled','a').close()
        run(['/bin/sh',target+'/bootstrap.sh'])
        run(['systemctl','start','TBox-antenna.service'])
        if not os.path.isfile(target+'/ready'):raise ValueError('I313')
        open(BASE+'/ready','w').write(version)
        return False
    profile=json.load(open(unpack+'/profiles.json'))[version]
    slots=partitions(open('/proc/mtd').read(),open('/sys/class/ubi/ubi0/mtd_num').read())
    images={x['partition']:x for x in profile['images']}
    pending=[]
    disk=os.statvfs(BASE)
    required=sum(capacity for _,actual,capacity in slots if not os.path.isfile(BASE+'/'+actual+'.old'))+42*1024*1024
    if disk.f_bavail*disk.f_frsize<required:raise ValueError('I314')
    # Read and verify every backup before the first partition write.
    for logical,actual,capacity in slots:
        image=images[logical];src=unpack+'/'+image['file']
        if digest(src)!=image['sha256'] or os.path.getsize(src)!=image['size'] or image['size']>capacity:raise ValueError('I102')
        current=BASE+'/'+actual+'.read'
        run(['mtdimg','-n',str(image['size']),'--read',actual,current])
        same=digest(current)==image['sha256'];os.unlink(current)
        if same:continue
        backup=BASE+'/'+actual+'.old'
        if not os.path.isfile(backup):
            # Full partition read must succeed; never write with a partial backup.
            run(['mtdimg','-n',str(capacity),'--read',actual,backup+'.new'])
            if os.path.getsize(backup+'.new')!=capacity:raise ValueError('I314')
            checksum=digest(backup+'.new');os.rename(backup+'.new',backup)
            with open(backup+'.sha256','w') as f:f.write(checksum)
        if not os.path.isfile(backup+'.sha256') or digest(backup)!=open(backup+'.sha256').read().strip():raise ValueError('I314')
        pending.append((actual,src,image,backup))
    changed=[]
    try:
        for actual,src,image,backup in pending:
            changed.append((actual,backup))
            run(['mtdimg','--flash',actual,src,'-s','1'])
            check=BASE+'/'+actual+'.read'
            run(['mtdimg','-n',str(image['size']),'--read',actual,check])
            if digest(check)!=image['sha256']:raise ValueError('I315')
            os.unlink(check)
    except Exception:
        for actual,backup in reversed(changed):
            run(['mtdimg','--flash',actual,backup,'-s','1'])
            restored=BASE+'/'+actual+'.restore-check'
            run(['mtdimg','-n',str(os.path.getsize(backup)),'--read',actual,restored])
            if digest(restored)!=digest(backup):raise ValueError('I317')
            os.unlink(restored)
        raise
    if pending:
        with open(BASE+'/reboot-from','w') as f:f.write(open('/proc/sys/kernel/random/boot_id').read().strip())
    open(BASE+'/ready','w').write(version)
    run(['sync'])
    return bool(pending)

if __name__=='__main__':
    try:
        reboot=main(sys.argv[1],sys.argv[2])
        print('VI_RADIO_REBOOT' if reboot else 'VI_RADIO_READY')
    except Exception as e:
        print('ERROR: '+(str(e) if re.match(r'^I\d{3}$',str(e)) else 'I310'))
        sys.exit(1)
