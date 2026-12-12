#!/usr/bin/env python3
"""Offline owner password recovery/generation. Never connects to the server."""
import argparse,base64,getpass,json,os,re,secrets
from pathlib import Path
def ensure_dependencies():
 """Install libraries before reading any key or prompting for secret input."""
 import subprocess,sys,venv
 probe='from cryptography.hazmat.primitives import hashes,serialization; from cryptography.hazmat.primitives.asymmetric import padding,rsa; from argon2.low_level import hash_secret_raw,Type'
 try:
  exec(probe,{})
  return
 except ImportError:
  pass
 folder=Path(__file__).resolve().parents[4]/'work/pairing-password-python'
 python=folder/('Scripts/python.exe' if os.name=='nt' else 'bin/python')
 if Path(sys.prefix).resolve()==folder.resolve():
  raise RuntimeError('Dependency setup did not complete; remove work/pairing-password-python and retry.')
 print('Preparing isolated password-tool dependencies...',flush=True)
 if not python.is_file():venv.EnvBuilder(with_pip=True).create(folder)
 ready=subprocess.run([str(python),'-c',probe],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
 if ready.returncode:
  subprocess.run([str(python),'-m','pip','install','--disable-pip-version-check','-r',
                  str(Path(__file__).with_name('requirements.txt'))],check=True)
  subprocess.run([str(python),'-c',probe],check=True)
 raise SystemExit(subprocess.call([str(python),str(Path(__file__).resolve()),*sys.argv[1:]]))

if __name__=='__main__':
 try:ensure_dependencies()
 except Exception as error:raise SystemExit('Could not prepare password-tool dependencies: '+str(error))

from cryptography.hazmat.primitives import hashes,serialization
from cryptography.hazmat.primitives.asymmetric import padding,rsa

ALPHABET='23456789ABCDEFGHJKLMNPQRSTUVWXYZ'

def normalize_vin(value):
 vin=value.strip().upper()
 if not re.fullmatch(r'[A-HJ-NPR-Z0-9]{17}',vin):
  raise ValueError('VIN must contain 17 letters/digits, excluding I, O and Q.')
 return vin

def generate(public_key,vin):
 from argon2.low_level import hash_secret_raw,Type
 vin=normalize_vin(vin)
 if not isinstance(public_key,rsa.RSAPublicKey) or public_key.key_size<3072:
  raise ValueError('Recovery requires an RSA public key of at least 3072 bits.')
 raw=''.join(secrets.choice(ALPHABET) for _ in range(16))
 password='-'.join(raw[n:n+4] for n in range(0,16,4))
 salt=secrets.token_bytes(16)
 digest=hash_secret_raw(raw.encode('ascii'),salt,time_cost=2,memory_cost=19456,
                        parallelism=1,hash_len=32,type=Type.ID,version=19)
 verifier='a2id-v1$'+base64.b64encode(salt).decode()+'$'+base64.b64encode(digest).decode()
 encrypted=public_key.encrypt(json.dumps({'v':1,'vin':vin,'password':password},separators=(',',':')).encode(),
  padding.OAEP(mgf=padding.MGF1(hashes.SHA256()),algorithm=hashes.SHA256(),label=None))
 return password,verifier,'VI-R1.'+base64.b64encode(encrypted).decode()

def recover(key,value):
 if not value.startswith('VI-R1.'):raise ValueError('Unsupported recovery value')
 plain=key.decrypt(base64.b64decode(value[6:],validate=True),padding.OAEP(mgf=padding.MGF1(hashes.SHA256()),algorithm=hashes.SHA256(),label=None))
 record=json.loads(plain)
 if record.get('v')!=1:raise ValueError('Unsupported record version')
 return record

def main():
 p=argparse.ArgumentParser(description='Offline vehicle-password recovery and generation')
 p.add_argument('action',nargs='?',choices=['init','recover','generate'])
 p.add_argument('--key-dir',type=Path,default=Path(__file__).resolve().parents[4]/'private/pairing-password')
 args=p.parse_args();os.umask(0o077);folder=args.key_dir.resolve()
 private=folder/'pairing-recovery-private.pem';public=folder/'pairing-recovery-public.pem'
 action=args.action
 if action is None:
  print('۱ / 1 — بازیابی رمز از مقدار دیتابیس\n۲ / 2 — ساخت رمز تصادفی جدید و مقادیر دیتابیس')
  action={'1':'recover','۱':'recover','2':'generate','۲':'generate'}.get(input('انتخاب: ').strip())
  if action is None:raise ValueError('گزینهٔ نامعتبر؛ ۱ یا ۲ را انتخاب کنید.')
 if action=='init':
  folder.mkdir(parents=True,exist_ok=True,mode=0o700)
  if private.exists() or public.exists():raise ValueError('Key files already exist; refusing replacement.')
  password=getpass.getpass('Private-key passphrase (empty for local file permissions only): ')
  if password and password!=getpass.getpass('Repeat passphrase: '):raise ValueError('Passphrases differ')
  key=rsa.generate_private_key(public_exponent=65537,key_size=4096)
  enc=serialization.BestAvailableEncryption(password.encode()) if password else serialization.NoEncryption()
  with private.open('xb') as f:f.write(key.private_bytes(serialization.Encoding.PEM,serialization.PrivateFormat.PKCS8,enc))
  with public.open('xb') as f:f.write(key.public_key().public_bytes(serialization.Encoding.PEM,serialization.PublicFormat.SubjectPublicKeyInfo))
  print('Created keys. Keep the private file offline; upload only the public file.')
 elif action=='recover':
  raw=private.read_bytes();phrase=getpass.getpass('Private-key passphrase: ').encode() if b'ENCRYPTED PRIVATE KEY' in raw else None
  key=serialization.load_pem_private_key(raw,password=phrase)
  value=getpass.getpass('Paste pairing_password_recovery: ').strip()
  record=recover(key,value)
  print('VIN:',record['vin']);print('Password:',record['password'])
 else:
  vin=normalize_vin(input('VIN خودرو: '))
  key=serialization.load_pem_public_key(public.read_bytes())
  password,verifier,recovery=generate(key,vin)
  print('\nVIN:',vin,'\nPassword:',password)
  print('\npairing_password_hash:\n'+verifier)
  print('\npairing_password_recovery:\n'+recovery)
  print('\nهر دو ستون باید برای همین خودرو هم‌زمان جایگزین شوند. ابزار تغییری روی سرور نداده است.')
  # VIN is restricted to ASCII letters/digits; generated values contain no SQL quotes.
  print('\nSQL (اجرا توسط مدیر):\nBEGIN;\nUPDATE subscriptions SET\n'
        "  pairing_password_hash = '"+verifier+"',\n"
        "  pairing_password_recovery = '"+recovery+"'\n"
        "WHERE vin = '"+vin+"';\nCOMMIT;")

if __name__=='__main__':
 try:main()
 except (ValueError,OSError) as e:raise SystemExit(str(e))
 except (KeyboardInterrupt,EOFError):raise SystemExit('\nلغو شد.')
