import ctypes as C, hashlib, time, gzip, json
from .common import ROOT, require, save_json
from .jlink_setup import ensure
from .backup import Backup
REGIONS=[('nar',0x17001a00,8),('toc2',0x17007c00,0x200),('user_sflash',0x17000800,0x800),('protection',0x17007600,0x200),('code0',0x10000000,0x108000),('code1',0x12000000,0x108000),('work',0x14000000,0x20000)]
# Work reads are not reproducible on this device. Owner explicitly excludes it
# from backup/restore and equality gates; no download may target Work.
FLASH_REGIONS=[region for region in REGIONS if region[0]!='work']
# Infineon CAT1C cyip_flashc_ect.h: MAIN_MAP bit 8, MAIN_BANK_MODE bit 12.
# WORK_BANK_MODE bit 13 is clear in these audited configurations: contiguous 128 KiB.
def validate_map(value):
    require(value in (0x511001,0x511101),'Unsupported FLASH_CTL=%08x; no write performed'%value)
    return value
def blocks_from_backup(base, images, folder):
    expected=bytearray(base);blocks=[]
    for x in images:
        address=int(x['address'],16);require(address in (0x10000000,0x10020000),'Unexpected MCU address')
        data=(folder/x['file']).read_bytes();off=address-0x10000000
        require(hashlib.sha256(data).hexdigest()==x['sha256'] and len(data)==x['size'],'MCU image changed')
        expected[off:off+len(data)]=data
        end=(off+len(data)+0x7fff)&~0x7fff
        require(end<=len(base),'MCU image out of bank')
        blocks.append((address,bytes(expected[off:end])))
    return bytes(expected),blocks
def validate_saved_region(actual,saved,name,blocks,recovery=False):
    require(len(actual)==len(saved),'MCU region size mismatch')
    if recovery and name=='code0':
        actual=bytearray(actual)
        for addr,data in blocks:
            off=addr-0x10000000
            require(0<=off<=off+len(data)<=len(saved),'Recovery range outside code bank')
            actual[off:off+len(data)]=saved[off:off+len(data)]
    require(actual==saved,'Connected MCU differs from saved backup outside permitted ranges: '+name+'; no flash performed')

def read_saved_region(link,addr,saved,name,blocks,recovery=False):
    if not recovery or name!='code0':return link.read(addr,len(saved))
    # Interrupted erase may leave unreadable ECC in target sectors. Read every
    # byte outside those sectors; never relax identity/other-bank validation.
    result=bytearray(saved);cursor=0
    for target,data in sorted(blocks):
        off=target-0x10000000;end=off+len(data)
        require(cursor<=off<=end<=len(saved),'Invalid recovery sector ranges')
        if cursor<off:result[cursor:off]=link.read(addr+cursor,off-cursor)
        cursor=end
    if cursor<len(saved):result[cursor:]=link.read(addr+cursor,len(saved)-cursor)
    return bytes(result)

class Link:
    def __init__(self,j,log):
        self.j=j;self.log=log
        for name,args,ret in [
          ('ExecCommand',[C.c_char_p,C.c_char_p,C.c_int],C.c_int),
          ('Open',[],C.c_char_p),('GetHWStatus',[C.c_void_p],None),
          ('ReadMemU32',[C.c_uint32,C.c_uint32,C.POINTER(C.c_uint32),C.POINTER(C.c_uint8)],C.c_int),
          ('WriteMem',[C.c_uint32,C.c_uint32,C.c_void_p],C.c_int),
          ('BeginDownload',[C.c_uint32],None),('EndDownload',[],C.c_int),
          ('SetLogFile',[C.c_char_p],None)]:
            f=getattr(j,'JLINKARM_'+name);f.argtypes=args;f.restype=ret
        self.cmd('DisableAutoUpdateFW');self.cmd('SuppressGUI 1')
        j.JLINKARM_SetLogFile(str(log.path/'jlink.log').encode())
        j.JLINKARM_EMU_GetList.argtypes=[C.c_int,C.c_void_p,C.c_int];j.JLINKARM_EMU_GetList.restype=C.c_int
        require(j.JLINKARM_EMU_GetList(1,None,0)==1,'Connect exactly one USB J-Link probe. If the driver is missing, install it from https://www.segger.com/downloads/jlink/')
        require(not j.JLINKARM_Open(),'J-Link probe open failed')
        # Closing/reopening for verification must not implicitly resume a partial image.
        self.cmd('SetSkipDebugDeInit = 1')
    def cmd(self,s):
        out=C.create_string_buffer(1024);r=self.j.JLINKARM_ExecCommand(s.encode(),out,1024)
        require(r>=0,'J-Link command rejected: '+s)
    def voltage(self):
        raw=C.create_string_buffer(256);self.j.JLINKARM_GetHWStatus(raw);mv=C.c_uint16.from_buffer(raw).value
        require(3000<=mv<=3500,'VTref outside audited programming range: %s mV'%mv);return mv
    def select(self,core,halt=False,speed=8000):
        self.cmd('Device = CYT2B95BAC_'+core);require(self.j.JLINKARM_TIF_Select(1)>=0,'SWD unavailable')
        self.j.JLINKARM_SetSpeed(speed);require(self.j.JLINKARM_Connect()==0,'SWD connect failed '+core)
        self.cmd('SetEnableMemCache = 0')
        if halt:self.j.JLINKARM_Halt();require(self.j.JLINKARM_IsHalted()==1,'Core not halted')
    def read(self,addr,size):
        require(size%4==0,'Unaligned read');data=bytearray()
        for off in range(0,size,16384):
            n=min(16384,size-off)//4;v=(C.c_uint32*n)();st=(C.c_uint8*n)(*([255]*n))
            r=self.j.JLINKARM_ReadMemU32(addr+off,n,v,st)
            require(r==n and not any(st),'SWD read failed at %08x'%(addr+off));data.extend(bytes(v))
        return bytes(data)
    def word(self,a):return int.from_bytes(self.read(a,4),'little')
    def set_map(self,value,allow_reset=False):
        validate_map(value)
        require(self.j.JLINKARM_IsHalted()==1,'Map change requires halted cores')
        current=self.word(0x40240000)
        if not (allow_reset and current==0x110000):validate_map(current)
        if current==value:return
        # Peripheral writes only, never a download/NVM operation.
        # Infineon requires MAIN_MAP to change in single-bank mode, then re-enable dual.
        for address,word in ((0x40240000,current&~0x1000),(0x40240000,value&~0x1000),
                             (0x40240000,value),(0x40240008,3)):
            data=C.c_uint32(word)
            require(self.j.JLINKARM_WriteMem(address,4,C.byref(data))==4,'Flash mapping register write failed')
        deadline=time.monotonic()+2
        while self.word(0x40240008)&3:
            require(time.monotonic()<deadline,'Flash cache invalidation timed out')
        require(self.word(0x40240000)==value,'Flash mapping readback mismatch')
    def prepare_program(self):
        # Reproduced on hardware: an application-halted M0 makes SEGGER_FL_Prepare
        # time out. Reset/halt before application startup clears that state.
        if not hasattr(self,'original_map'):
            self.original_map=validate_map(self.word(0x40240000))
        self.map_changed=True
        self.log.say('Reset/halt before flash loader')
        self.j.JLINKARM_SetResetType(8)
        require(self.j.JLINKARM_Reset()>=0,'Reset/halt before programming failed')
        require(self.j.JLINKARM_IsHalted()==1,'Reset did not halt M0')
        require(self.word(0x40240000)==0x110000,'Unexpected reset mapping; no flash performed')
        self.set_map(0x511001,allow_reset=True)
    def normalize_map(self):
        before=validate_map(self.word(0x40240000));self.original_map=before
        if before==0x511001:return
        # Both cores must already be stopped. Verify the complete physical-bank swap.
        first=self.read(0x10000000,0x108000);second=self.read(0x12000000,0x108000)
        self.map_changed=True
        self.set_map(0x511001)
        require(self.read(0x10000000,len(second))==second and self.read(0x12000000,len(first))==first,
                'Physical-bank mapping verification failed')
        self.log.say('Mapping B -> A verified; physical bank 0 selected, no flash written yet')
    def restore_map(self):
        if getattr(self,'map_changed',False):self.set_map(self.original_map,allow_reset=True);self.map_changed=False
    def stable100(self):
        for i in range(100):
            self.voltage();require(self.word(0xe000ed00)==0x410cc601,'M0 CPUID mismatch')
            self.read(0x10025000,4);time.sleep(.1)
        self.log.say('100/100 uncached CPUID + flash reads passed')
    def identity(self,allow_reset=False):
        require(self.word(0xe000ed00)==0x410cc601,'Unexpected MCU')
        require(self.word(0x17001a00)==0x80,'MCU protection state differs; no unlock/mass erase allowed')
        require(self.word(0x17007c0c)==0x10000000,'Unexpected boot vector')
        value=self.word(0x40240000)
        if not (allow_reset and value==0x110000):validate_map(value)
        self.log.say('FLASH_CTL=%08x'%value)
def load_snapshot(log, manifest):
    root=log.backup_path/'mcu-session'
    complete=root/'complete.private.json'
    require(complete.is_file(),'No complete MCU backup for this VIN. Run option 1 first.')
    info=json.loads(complete.read_text())
    require(info.get('schema')==2 and info.get('excluded')==['work'] and info.get('package')==manifest['package']['sha256'],
            'MCU backup format/package mismatch')
    store=Backup(root);data={}
    for name,addr,size in FLASH_REGIONS:
        require(store.existing(name),'Missing MCU backup: '+name)
        with gzip.open(root/(name+'.private.gz'),'rb') as f:data[name]=f.read()
        require(len(data[name])==size,'MCU backup size mismatch: '+name)
        require(hashlib.sha256(data[name]).hexdigest()==info['hashes'].get(name),
                'MCU backup completion record mismatch: '+name)
    validate_map(info['mapping'])
    return data,info

def backup_only(log, manifest):
    root=log.backup_path/'mcu-session'
    require(not root.exists(),'MCU backup folder already exists; preserve it and inspect before replacing.')
    j=ensure(log);link=Link(j,log)
    try:
        link.select('M0');link.identity();link.voltage()
        link.select('M0',halt=True);link.select('M4',halt=True);link.select('M0',halt=True)
        mapping=validate_map(link.word(0x40240000))
        log.phase('backup-mcu');data={}
        log.say('Work excluded: not a recovery backup, never restored or programmed')
        # Read in the current mapping; backup never remaps or programs the MCU.
        for name,addr,size in FLASH_REGIONS:
            first=link.read(addr,size)
            require(first==link.read(addr,size),'Unstable MCU backup: '+name)
            data[name]=first;log.say('Backup read verified: '+name)
        store=Backup(root)
        for name,value in data.items():store.bytes(name,value)
        save_json(root/'complete.private.json',{'schema':2,'excluded':['work'],'mapping':mapping,
                  'package':manifest['package']['sha256'],
                  'hashes':{n:hashlib.sha256(v).hexdigest() for n,v in data.items()}})
        load_snapshot(log,manifest)
        log.phase('backup-complete')
        log.say('Backup complete. Disconnect/reconnect the probe, then run option 2. No flash performed.')
    finally:
        try:
            for core in ('M4','M0'):
                try:link.select(core);j.JLINKARM_Go()
                except Exception as e:log.say('Core resume failed: '+str(e))
        finally:j.JLINKARM_Close()

def flash(log, manifest, folder, read_test=True, saved_backup=False, recovery=False):
    require(not recovery or saved_backup,'Recovery requires the original saved backup')
    if saved_backup:read_test=False
    # Validate saved files before even opening the probe.
    snapshot,info=load_snapshot(log,manifest) if saved_backup else (None,None)
    j=ensure(log);link=Link(j,log);programming=False;verified=False
    try:
        link.select('M0');link.identity(allow_reset=recovery);link.voltage()
        if read_test:log.phase('read-test-running',vtref_mv=link.voltage());link.stable100()
        else:log.phase('timed-read-tests-skipped',reason='explicit developer option')
        link.select('M0',halt=True)
        if read_test:log.phase('read-test-m0-halted');link.stable100()
        link.select('M4',halt=True);link.select('M0',halt=True)
        if read_test:log.phase('read-test-both-halted');link.stable100()
        link.identity(allow_reset=recovery)
        if recovery and link.word(0x40240000)==0x110000:
            link.set_map(0x511001,allow_reset=True)
        if saved_backup:
            current=validate_map(link.word(0x40240000))
            backup=dict(snapshot)
            if info['mapping']==0x511101:
                backup['code0'],backup['code1']=backup['code1'],backup['code0']
            _,recovery_blocks=blocks_from_backup(backup['code0'],manifest['mcu'],folder)
            # Match the saved device contents before any register or flash write.
            # This is validation, not another backup or timed read test.
            log.phase('validate-saved-backup')
            for name,addr,size in FLASH_REGIONS:
                physical=('code1' if name=='code0' else 'code0') if current==0x511101 and name.startswith('code') else name
                actual=read_saved_region(link,addr,backup[physical],physical,recovery_blocks,recovery)
                validate_saved_region(actual,backup[physical],physical,recovery_blocks,recovery)
                log.say('Saved backup matched outside permitted flash sectors: '+physical)
            link.original_map=current

        else:
            link.normalize_map()
            log.phase('backup-mcu');backup={};metadata=[]
            store=Backup(log.backup_path/'mcu')
            for name,addr,size in FLASH_REGIONS:
                first=link.read(addr,size);second=link.read(addr,size)
                require(first==second,'Unstable MCU memory '+name+'; no write performed')
                backup[name]=first
                if not name.startswith('code'):store.bytes(name,first)
                metadata.append({'name':name,'address':addr,'size':size,'sha256':hashlib.sha256(first).hexdigest()})
                log.say('Double-read verified (code banks kept in memory only): '+name)
            save_json(log.path/'backup-manifest.private.json',metadata)
        expected,blocks=blocks_from_backup(backup['code0'],manifest['mcu'],folder)
        # Recheck source immediately before download, not only before backup.
        if not saved_backup:
            for name,addr,size in FLASH_REGIONS:require(link.read(addr,size)==backup[name],'MCU changed before programming: '+name)
        link.prepare_program()
        link.voltage();j.JLINKARM_SetSpeed(1000)
        log.say('Programming speed: 1000 kHz (read/verify: 8000 kHz)')
        link.cmd('SetVerifyDownload = 1');log.phase('programming-mcu');programming=True
        j.JLINKARM_BeginDownload(0)
        for addr,data in blocks:
            require(j.JLINKARM_WriteMem(addr,len(data),C.create_string_buffer(data))==len(data),'Download buffer failed')
        result=j.JLINKARM_EndDownload()
        require(result>=0,'MCU programming failed (J-Link %d); flash may be partially erased. Preserve original backup and jlink.log; use recovery, not a new backup.'%result)
        log.phase('verify-mcu')
        j.JLINKARM_Close();require(not j.JLINKARM_Open(),'Independent reconnect failed');link.select('M0',halt=True)
        link.cmd('SetSkipDebugDeInit = 1')
        link.identity()
        for name,addr,size in FLASH_REGIONS:
            want=expected if name=='code0' else backup[name]
            require(link.read(addr,size)==want,'Independent readback mismatch '+name)
        verified=True;j.JLINKARM_SetResetType(0);require(j.JLINKARM_Reset()>=0,'Reset failed')
        j.JLINKARM_Go();time.sleep(1);require(j.JLINKARM_IsHalted()==0,'MCU remains halted')
        log.phase('success',package_sha256=manifest['package']['sha256'])
    finally:
        # Never resume a partially programmed image automatically.
        try:
            if not programming and not recovery:
                try:link.restore_map()
                except Exception as e:
                    log.say('Could not restore original map; keeping cores stopped: '+str(e))
                else:
                    for core in ('M4','M0'):
                        try:link.select(core);j.JLINKARM_Go()
                        except Exception as e:log.say('Core resume failed: '+str(e))
        finally:
            if not verified and (programming or recovery):
                try:
                    j.JLINKARM_Halt()
                    log.say('Failure cleanup: M0 halted=%s'%j.JLINKARM_IsHalted())
                except Exception as e:log.say('Could not confirm halt after failure: '+str(e))
            j.JLINKARM_Close()
