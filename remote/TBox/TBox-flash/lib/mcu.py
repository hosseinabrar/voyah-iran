import ctypes as C, hashlib, time
from .common import ROOT, require, save_json
from .jlink_setup import ensure
from .backup import Backup
REGIONS=[('nar',0x17001a00,8),('toc2',0x17007c00,0x200),('user_sflash',0x17000800,0x800),('protection',0x17007600,0x200),('code0',0x10000000,0x108000),('code1',0x12000000,0x108000),('work0',0x14000000,0x10000),('work1',0x15000000,0x10000)]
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
    def cmd(self,s):
        out=C.create_string_buffer(1024);r=self.j.JLINKARM_ExecCommand(s.encode(),out,1024)
        require(r>=0,'J-Link command rejected: '+s)
    def voltage(self):
        raw=C.create_string_buffer(256);self.j.JLINKARM_GetHWStatus(raw);mv=C.c_uint16.from_buffer(raw).value
        require(3000<=mv<=3500,'VTref outside audited programming range: %s mV'%mv);return mv
    def select(self,core,halt=False,speed=100):
        self.cmd('Device = CYT2B95BAC_'+core);require(self.j.JLINKARM_TIF_Select(1)>=0,'SWD unavailable')
        self.j.JLINKARM_SetSpeed(speed);require(self.j.JLINKARM_Connect()==0,'SWD connect failed '+core)
        self.cmd('SetEnableMemCache = 0')
        if halt:self.j.JLINKARM_Halt();require(self.j.JLINKARM_IsHalted()==1,'Core not halted')
    def read(self,addr,size):
        require(size%4==0,'Unaligned read');data=bytearray()
        for off in range(0,size,1024):
            n=min(1024,size-off)//4;v=(C.c_uint32*n)();st=(C.c_uint8*n)(*([255]*n))
            r=self.j.JLINKARM_ReadMemU32(addr+off,n,v,st)
            require(r==n and not any(st),'SWD read failed at %08x'%(addr+off));data.extend(bytes(v))
        return bytes(data)
    def word(self,a):return int.from_bytes(self.read(a,4),'little')
    def stable100(self):
        for i in range(100):
            self.voltage();require(self.word(0xe000ed00)==0x410cc601,'M0 CPUID mismatch')
            self.read(0x10025000,4);time.sleep(.1)
        self.log.say('100/100 uncached CPUID + flash reads passed')
    def identity(self):
        require(self.word(0xe000ed00)==0x410cc601,'Unexpected MCU')
        require(self.word(0x17001a00)==0x80,'MCU protection state differs; no unlock/mass erase allowed')
        require(self.word(0x17007c0c)==0x10000000,'Unexpected boot vector')
        require(self.word(0x40240000)==0x511001,'Unsupported flash map; only audited dual-bank configuration allowed')
def flash(log, manifest, folder):
    j=ensure(log);link=Link(j,log);programming=False;verified=False
    try:
        link.select('M0');link.identity();log.phase('read-test-running',vtref_mv=link.voltage());link.stable100()
        link.select('M0',halt=True);log.phase('read-test-m0-halted');link.stable100()
        link.select('M4',halt=True);link.select('M0',halt=True)
        log.phase('read-test-both-halted');link.stable100();link.identity();link.select('M0',halt=True,speed=1000)
        log.phase('backup-mcu');backup={};metadata=[]
        store=Backup(log.backup_path/'mcu')
        for name,addr,size in REGIONS:
            first=link.read(addr,size);second=link.read(addr,size)
            require(first==second,'Unstable MCU memory '+name+'; no write performed')
            backup[name]=first
            if not name.startswith('code'):store.bytes(name,first)
            metadata.append({'name':name,'address':addr,'size':size,'sha256':hashlib.sha256(first).hexdigest()})
            log.say('Double-read verified (code banks kept in memory only): '+name)
        save_json(log.path/'backup-manifest.private.json',metadata)
        expected,blocks=blocks_from_backup(backup['code0'],manifest['mcu'],folder)
        # Recheck source immediately before download, not only before backup.
        for name,addr,size in REGIONS:require(link.read(addr,size)==backup[name],'MCU changed before programming: '+name)
        link.voltage();link.cmd('SetVerifyDownload = 1');log.phase('programming-mcu');programming=True
        j.JLINKARM_BeginDownload(0)
        for addr,data in blocks:
            require(j.JLINKARM_WriteMem(addr,len(data),C.create_string_buffer(data))==len(data),'Download buffer failed')
        require(j.JLINKARM_EndDownload()>=0,'MCU programming failed; do not power cycle; preserve logs')
        log.phase('verify-mcu')
        j.JLINKARM_Close();require(not j.JLINKARM_Open(),'Independent reconnect failed');link.select('M0',halt=True)
        link.identity()
        for name,addr,size in REGIONS:
            want=expected if name=='code0' else backup[name]
            require(link.read(addr,size)==want,'Independent readback mismatch '+name)
        verified=True;j.JLINKARM_SetResetType(0);require(j.JLINKARM_Reset()>=0,'Reset failed')
        j.JLINKARM_Go();time.sleep(1);require(j.JLINKARM_IsHalted()==0,'MCU remains halted')
        log.phase('success',package_sha256=manifest['package']['sha256'])
    finally:
        # Never resume a partially programmed image automatically.
        if not programming:
            for core in ('M4','M0'):
                try:link.select(core);j.JLINKARM_Go()
                except Exception:pass
        j.JLINKARM_Close()
