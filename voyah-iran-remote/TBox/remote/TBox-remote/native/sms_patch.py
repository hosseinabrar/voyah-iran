"""OFFLINE BUILD ONLY. Never include this module in device payloads."""
import binascii, hashlib, struct, sys
X_ORIGINAL='25b8787e5bfe471abb4329c4128e942dab89544ffab4b7aca3e8901b105ed721'
X_SIGNAL='0396fb7a3d1cf19866e4d02bb6043590dd433873fc38d3650b8def21e647654a'
X_SMS='272602c471fb3559aae44950a732546849da124183f91dd6014edf1a08e92276'
X_FINAL='f4ce52c96f78e8790753da5f5ab6519ace823698fdeeb6ee8c1bddb56233e1d0'
PROFILES={
 '70a7ba5f45fe638e59aed836c765975151b976dcd97f116c130c69e2bf5371c5':(0x376ec,'4bd0ff97','053284b31f47e7616e1509c9afac28b7015aaa5698f12b8a5d9a2bd96d163f43'),
 '5b0465d6dfdd1c7aaa74809776537d57bd161f9994957922083117750f285eef':(0x376ec,'4bd0ff97','967f85be725c63b1983fb95e5c1c100a8a3d29925a94ef4211ac80478622c76e'),
 '545d9f54988ed1442c3e47ae7133efc7f240fe67a96f5d541353825b6dc8b8ef':(0x373fc,'c7d0ff97','c3dc06abaa8af8b97c574993dde078bc8684ed317d46c7e282516727acf3d285'),
 'd1c3ff7748e6dc0a4d2ee5486049f89d4d39be123ba44755124473085b436532':(0x35bbc,'03d2ff97','9f4d06f7ad6c4a73a4eade0b20123a70be4ac3f89ac0676581b679f3e3da1749'),
 X_SMS:(0x42b3c,'4a9eff97',X_FINAL)}
VT_UNICODE='967f85be725c63b1983fb95e5c1c100a8a3d29925a94ef4211ac80478622c76e'
VT_FINAL='4c76fddfdb29cf061653921bb4a0ccc985ee6a041164c159b23dc10f8a864fd6'
FINAL=(set(p[2] for p in PROFILES.values())-{VT_UNICODE})|{VT_FINAL}
def digest(b):return hashlib.sha256(b).hexdigest()
def read(p):
 with open(p,'rb') as f:return f.read()
def write(p,b,mode=0o600):
 with open(p+'.new','wb') as f:f.write(b);f.flush();os.fsync(f.fileno())
 os.chmod(p+'.new',mode);os.rename(p+'.new',p)
def patch(source):
 h=digest(source)
 if h in FINAL:return source
 if h==VT_UNICODE:
  # VT's cached network-type 0 rejects even registered CS+PS. For SMS only,
  # use the OEM refresh-and-check PS registration getter (home or roaming).
  # Modem send/ack remains authoritative; voice/eCall paths are unchanged.
  b=bytearray(source)
  if binascii.hexlify(b[0x379d4:0x379d8]).decode()!='58f8ff97':raise ValueError('SMS registration instruction mismatch')
  b[0x379d4:0x379d8]=binascii.unhexlify('1ffbff97')
  result=bytes(b) if sys.version_info[0]>=3 else str(b)
  if digest(result)!=VT_FINAL:raise ValueError('SMS registration output mismatch')
  return result
 b=bytearray(source)
 if h in (X_ORIGINAL,X_SIGNAL):
  # Exact wrapper from native/build-sms-patch.py; Signal+SMS+original Voice init.
  wrapper=binascii.unhexlify('ffc300d1fd7b00a9fd030091e00701a9e21300f954eafe97e10f40f9e21340f99f4cff971e55ff97e10f40f9e21340f9ce52ff97e00741a9e21340f97258ff97fd7b40a9ffc30091c0035fd6')
  b[0x6df80:0x6df80+len(wrapper)]=wrapper
  struct.pack_into('<I',b,0x1ec0c,0x94000000|((0x6df80-0x1ec0c)//4))
  struct.pack_into('<Q',b,0xd0,0x6df80+len(wrapper));struct.pack_into('<Q',b,0xd8,0x6df80+len(wrapper))
  source=bytes(b) if sys.version_info[0]>=3 else str(b);h=digest(source)
  if h!=X_SMS:raise ValueError('SMS initialization patch mismatch')
 if h not in PROFILES:raise ValueError('Unsupported OEM SMS binary')
 offset,expected,out=PROFILES[h]
 if binascii.hexlify(b[offset:offset+4]).decode()!=expected:raise ValueError('SMS instruction mismatch')
 # Select the existing OEM UTF-8 -> UCS-2BE conversion (format 2), independent
 # of carrier cache overrides. Only replaces the sendSmsFormat readInt call.
 b[offset:offset+4]=binascii.unhexlify('40008052')
 result=bytes(b) if sys.version_info[0]>=3 else str(b)
 if digest(result)!=out:raise ValueError('SMS output hash mismatch')
 return patch(result) if out==VT_UNICODE else result
