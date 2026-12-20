"""Deterministic X authentication failures; no device or secret material."""
import sys, unittest
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'telemetry-payload'))
from mpu_auth import Transport, AuthError, response

FRAME=dict(id=0x58,channel=1,count=3,interval=2,data=[0,0,0,0,0,0,255,0])
KEY=bytes(range(16)); NONCE=bytes(range(1,9))

class TransportTests(unittest.TestCase):
 def setUp(self):
  self.now=0.;self.sent=[];self.reads=0;self.nonces=[b'\xff'*8,NONCE]
  def key(until):self.reads+=1;return KEY
  def nonce():return self.nonces.pop(0) if len(self.nonces)>1 else self.nonces[0]
  def send(mid,data):self.sent.append((mid,data));return True
  def sleep(delay):self.now+=delay
  self.t=Transport(key,nonce,send,lambda:self.now,sleep)
 def test_fresh_challenge(self):
  self.t.transmit([FRAME],True,10)
  self.assertEqual(self.sent,[(0x58,bytes(FRAME['data'])),(0x48,response(KEY,NONCE))])
 def test_stale_and_sentinel_challenges(self):
  for nonce in (NONCE,b'\x00'*8,b'\xff'*8):
   self.setUp();self.nonces=[nonce]
   with self.assertRaises(AuthError):self.t.transmit([FRAME],True,10)
   self.assertEqual(len(self.sent),1)
 def test_nonce_cannot_be_reused(self):
  self.t.last_challenge=NONCE
  with self.assertRaises(AuthError):self.t.transmit([FRAME],True,10)
  self.assertEqual(len(self.sent),1)
 def test_deadline_before_key_or_can(self):
  with self.assertRaises(AuthError):self.t.transmit([FRAME],True,0)
  self.assertEqual((self.reads,self.sent),(0,[]))
 def test_whole_batch_validated_before_send(self):
  with self.assertRaises(AuthError):self.t.transmit([FRAME,dict(FRAME,id=0x7e)],True,10)
  self.assertEqual((self.reads,self.sent),(0,[]))
 def test_invalid_key_no_can(self):
  self.t.read_key=lambda until:b'\xff'*16
  with self.assertRaises(AuthError):self.t.transmit([FRAME],True,10)
  self.assertEqual(self.sent,[])
 def test_response_failure_not_retried(self):
  def send(mid,data):self.sent.append(mid);return mid!=0x48
  self.t.send=send
  with self.assertRaises(AuthError):self.t.transmit([FRAME],True,10)
  self.assertEqual(self.sent,[0x58,0x48]);self.assertEqual(self.t.last_challenge,NONCE)
 def test_non_authenticated_frame_does_not_read_key(self):
  self.t.transmit([FRAME],False,10)
  self.assertEqual(self.reads,0);self.assertEqual(len(self.sent),1)

if __name__=='__main__':unittest.main()
