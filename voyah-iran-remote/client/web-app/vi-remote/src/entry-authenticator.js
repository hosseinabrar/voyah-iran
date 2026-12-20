// Device-local entry verification; paired TBox authorization remains independent.
// Local assertion validation is not a replacement for production server/TBox authorization.
const encoder=new TextEncoder();
export const encode=buffer=>btoa(String.fromCharCode(...new Uint8Array(buffer))).replaceAll('+','-').replaceAll('/','_').replaceAll('=','');
export const decode=text=>Uint8Array.from(atob(text.replaceAll('-','+').replaceAll('_','/')),c=>c.charCodeAt(0));
const equal=(a,b)=>a.length===b.length&&a.every((v,i)=>v===b[i]);
export function derToRaw(signature){
 const d=new Uint8Array(signature);let at=0;
 function byte(){if(at>=d.length)throw Error('signature');return d[at++]}
 function integer(){
  if(byte()!==2)throw Error('signature');const n=byte();
  if(n<1||n>33||at+n>d.length)throw Error('signature');
  let value=d.slice(at,at+n);at+=n;
  if(value[0]&128)throw Error('signature');
  if(value.length>1&&value[0]===0){if(!(value[1]&128))throw Error('signature');value=value.slice(1)}
  if(value.length>32)throw Error('signature');const out=new Uint8Array(32);out.set(value,32-value.length);return out;
 }
 if(byte()!==48||byte()!==d.length-2)throw Error('signature');
 const r=integer(),s=integer();if(at!==d.length)throw Error('signature');
 return new Uint8Array([...r,...s]);
}
export async function validateResponse(credential,challenge,type,rpID,origin,record=null){
 const response=credential.response;
 const client=new Uint8Array(response.clientDataJSON);
 const data=JSON.parse(new TextDecoder().decode(client));
 if(data.type!==type||data.challenge!==encode(challenge)||data.origin!==origin||data.crossOrigin===true)throw Error('client_data');
 const auth=new Uint8Array(type==='webauthn.create'?response.getAuthenticatorData():response.authenticatorData);
 const rpHash=new Uint8Array(await crypto.subtle.digest('SHA-256',encoder.encode(rpID)));
 if(auth.length<37||!equal(auth.slice(0,32),rpHash)||(auth[32]&5)!==5)throw Error('user_verification');
 const counter=new DataView(auth.buffer,auth.byteOffset,auth.byteLength).getUint32(33);
 if(record){
  if(encode(credential.rawId)!==record.id)throw Error('credential_mismatch');
  if(record.counter>0&&counter>0&&counter<=record.counter)throw Error('counter');
  const key=await crypto.subtle.importKey('spki',decode(record.publicKey),{name:'ECDSA',namedCurve:'P-256'},false,['verify']);
  const clientHash=new Uint8Array(await crypto.subtle.digest('SHA-256',client));
  if(!await crypto.subtle.verify({name:'ECDSA',hash:'SHA-256'},key,derToRaw(response.signature),new Uint8Array([...auth,...clientHash])))throw Error('signature');
 }
 return counter;
}
export function createAuthenticator({storage=localStorage,credentials=navigator.credentials,rpID=location.hostname,origin=location.origin}={}){
 const key='vi-entry-opt-in-v2';
 function read(){
  const raw=storage.getItem(key);if(!raw)return null;const r=JSON.parse(raw);
  if(r.version!==1||r.origin!==origin||!r.id||!r.publicKey||!Number.isInteger(r.counter))throw Error('storage');return r;
 }
 async function authenticate(signal,action){
  let record=read();const challenge=crypto.getRandomValues(new Uint8Array(32));
  if(action==='enable' ? !!record : !record)throw Error('state');
  if(!record){
   const credential=await credentials.create({signal,publicKey:{
    challenge,rp:{id:rpID,name:'وویا ایران ریموت'},
    user:{id:crypto.getRandomValues(new Uint8Array(32)),name:'VI Remote',displayName:'وویا ایران ریموت'},
    pubKeyCredParams:[{type:'public-key',alg:-7}],timeout:60000,attestation:'none',
    authenticatorSelection:{authenticatorAttachment:'platform',residentKey:'required',userVerification:'required'}
   }});
   if(!credential||signal?.aborted)throw Error('cancelled');
   const counter=await validateResponse(credential,challenge,'webauthn.create',rpID,origin);
   const publicKey=credential.response.getPublicKey?.();
   if(!publicKey||credential.response.getPublicKeyAlgorithm?.()!==-7)throw Error('unsupported');
   record={version:1,origin,id:encode(credential.rawId),publicKey:encode(publicKey),counter};
  }else{
   const credential=await credentials.get({signal,publicKey:{challenge,rpId:rpID,
    allowCredentials:[{type:'public-key',id:decode(record.id),transports:['internal']}],
    userVerification:'required',timeout:60000,hints:['client-device']}});
   if(!credential||signal?.aborted)throw Error('cancelled');
   record.counter=await validateResponse(credential,challenge,'webauthn.get',rpID,origin,record);
  }
  if(signal?.aborted)throw Error('cancelled');
  if(action==='disable')storage.removeItem(key);
  else storage.setItem(key,JSON.stringify(record));
  return true;
 }
 return {read,authenticate};
}
