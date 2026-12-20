import os,re,shlex,subprocess,time,tempfile
from pathlib import Path
from .common import ROOT, Stop, require, run
class Adb:
    def __init__(self,log):
        self.log=log;self.serial=None;self.console=False
        self.exe=ROOT/'tools'/('windows/adb.exe' if os.name=='nt' else 'macos/adb')
        require(self.exe.exists(),'Bundled ADB missing; prepare package first')
        if os.name!='nt':self.exe.chmod(0o755)
    def choose(self):
        raw=run([self.exe,'devices'],timeout=20)
        devices=re.findall(r'^([^\s]+)\s+device\s*$',raw,re.M)
        require(len(devices)==1,'Connect exactly one TBox by USB. ADB devices: '+str(devices))
        require(':' not in devices[0],'Direct USB required, not TCP ADB')
        self.serial=devices[0]
    def command(self,args,timeout=60,log=True):
        return run([self.exe,'-s',self.serial]+args,timeout,self.log if log else None)
    def shell(self,code,timeout=60,log=True):
        # Explicit marker catches old ADB versions that lose remote exit codes.
        wrapped="sh -c "+shlex.quote("set -e; "+code)+"; r=$?; printf '\\nVI_FLASH_RC=%s\\n' \"$r\""
        if self.console:return self.console_shell(code,timeout)
        try:out=self.command(['shell',wrapped],min(timeout,10) if code=='id -u' else timeout,False).replace('\r','')
        except (subprocess.TimeoutExpired,Stop):
            if code!='id -u':raise
            self.console=True;return self.console_shell(code,30)
        match=re.search(r'\nVI_FLASH_RC=(\d+)\s*$',out)
        if match is None and code=='id -u':
            self.console=True;return self.console_shell(code,30)
        require(match is not None,'No shell response. Root ADB console required; unlock factory login first (default may be 12345).')
        text=out[:match.start()]
        if log:self.log.say(text.strip())
        require(match[1]=='0','Remote command failed ('+match[1]+'): '+text[-1500:])
        return text.strip()
    def push(self,local,remote):
        # Host Windows newline translation must never reach the Linux shell.
        local=Path(local)
        if str(remote).endswith('.sh'):
            data=local.read_bytes().replace(b'\r\n',b'\n')
            with tempfile.NamedTemporaryFile(dir=self.log.path,suffix='.sh',delete=False) as f:
                temporary=Path(f.name);f.write(data)
            try:self.command(['push',str(temporary),remote],timeout=300)
            finally:temporary.unlink()
        else:self.command(['push',str(local),remote],timeout=300)
    def pull(self,remote,local):self.command(['pull',remote,str(local)],timeout=300)
    def wait_new_boot(self,old,timeout=180):
        deadline=time.monotonic()+timeout
        while time.monotonic()<deadline:
            time.sleep(3)
            try:
                self.choose();boot=self.shell('cat /proc/sys/kernel/random/boot_id',log=False,timeout=6)
                if boot!=old:return boot
            except Exception:continue
        raise Stop('New boot not confirmed; no second flash or automatic rollback attempted')

    def console_shell(self,code,timeout):
        """Factory login console; never log password or echoed console transcript."""
        import queue,threading
        proc=subprocess.Popen([str(self.exe),'-s',self.serial,'shell','-tt'],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
        q=queue.Queue()
        def read():
            try:
                while True:
                    b=os.read(proc.stdout.fileno(),1024)
                    if not b:break
                    q.put(b)
            finally:q.put(b'')
        threading.Thread(target=read,daemon=True).start()
        text='';sent_user=False;sent_password=False;sent_command=False;deadline=time.monotonic()+timeout
        try:
            while time.monotonic()<deadline:
                try:b=q.get(timeout=.5)
                except queue.Empty:continue
                if not b:break
                text+=b.decode('utf-8','replace').replace('\r','')
                if not sent_user and re.search(r'login:\s*$',text,re.I):
                    proc.stdin.write(b'root\n');proc.stdin.flush();sent_user=True;text=''
                elif not sent_password and re.search(r'password:\s*$',text,re.I):
                    proc.stdin.write(b'12345\n');proc.stdin.flush();sent_password=True;text=''
                elif not sent_command and re.search(r'[#\$]\s*$',text):
                    wrapped="sh -c "+shlex.quote("set -e; "+code)+"; r=$?; printf '\\nVI_FLASH_RC=%s\\n' \"$r\"\n"
                    proc.stdin.write(wrapped.encode());proc.stdin.flush();sent_command=True;text=''
                elif sent_command:
                    match=re.search(r'(?:^|\n)VI_FLASH_RC=(\d+)\s*(?:\n|$)',text)
                    if match:
                        # First line is terminal echo of our command.
                        result=text[:match.start()].split('\n',1)[-1].strip()
                        require(match[1]=='0','Console command failed: '+result[-1000:]);return result
                if 'Login incorrect' in text or (sent_password and re.search(r'login:\s*$',text,re.I)):
                    raise Stop('Factory root/12345 login rejected; no writes performed')
            raise Stop('Factory console login/command timeout; no unattended password guessing')
        finally:
            proc.kill();proc.communicate(timeout=5)
