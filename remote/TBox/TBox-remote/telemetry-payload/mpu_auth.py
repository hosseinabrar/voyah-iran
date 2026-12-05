# -*- coding: utf-8 -*-
"""Original-X authenticated transport. MCU still owns CAN; BCM still authenticates.
No keys, challenges or responses may be logged or persisted by this module.
The caller owns the vehicle-command lock and OEM preconditions/readback.
"""
import struct,time

class AuthError(Exception):
 pass

def response(key,challenge):
 if len(key)!=16 or len(challenge)!=8:raise AuthError('invalid_auth_size')
 k=struct.unpack('>4I',key);y,z=struct.unpack('>2I',challenge);total=0;mask=0xffffffff
 for unused in range(32):
  y=(y+((((z<<4)^(z>>5))+z)^(total+k[total&3])))&mask
  total=(total+0x9e3779b9)&mask
  z=(z+((((y<<4)^(y>>5))+y)^(total+k[(total>>11)&3])))&mask
 return b'\x00\x00'+struct.pack('>2I',y,z)[2:]

def valid(value,length):
 return value is not None and len(value)==length and value not in (b'\x00'*length,b'\xff'*length)

class Transport(object):
 def __init__(self,read_key,read_challenge,send,clock,sleep=time.sleep):
  self.read_key=read_key;self.read_challenge=read_challenge;self.send=send
  self.clock=clock;self.sleep=sleep;self.last_challenge=None
 def transmit(self,frames,auth,deadline):
  # Validate the entire batch before any side effects. Only queue slots proven
  # enabled in this exact X firmware are supported by this adapter.
  for frame in frames:
   if frame['id'] not in (0x58,0xa8) or frame['channel']!=1 or len(frame['data'])!=8:
    raise AuthError('unsupported_x_frame')
   if frame['count']!=3 or frame['interval']!=2:raise AuthError('unsupported_x_timing')
  if self.clock()+2.5>=deadline:raise AuthError('auth_deadline')
  key=None
  try:
   if auth:
    key=self.read_key(deadline)
    if not valid(key,16):raise AuthError('device_key_unavailable')
   for frame in frames:
    if self.clock()+2.5>=deadline:raise AuthError('auth_deadline')
    before=self.read_challenge() if auth else None
    if not self.send(frame['id'],struct.pack('8B',*frame['data'])):raise AuthError('request_rejected')
    if not auth:continue
    until=min(deadline-.25,self.clock()+2.0);challenge=None
    while self.clock()<until:
     candidate=self.read_challenge()
     if valid(candidate,8) and candidate!=before and candidate!=self.last_challenge:
      challenge=candidate;break
     self.sleep(.05)
    if challenge is None:raise AuthError('fresh_challenge_timeout')
    # Consume once, even when the following send fails. Never retry a response.
    self.last_challenge=challenge
    answer=response(key,challenge)
    if self.clock()>=deadline-.1:raise AuthError('auth_deadline')
    if not self.send(0x48,answer):raise AuthError('response_rejected')
    answer=None
  finally:
   # Python cannot guarantee physical memory erasure; never claim secure zeroing.
   key=None
