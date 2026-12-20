// Treat shared text as data. A map viewport is not necessarily the destination.
const pair=/^\s*(?:loc:)?(-?\d{1,3}(?:\.\d+)?)\s*[,،]\s*(-?\d{1,3}(?:\.\d+)?)\s*(?:\([^)]*\))?$/i;
export function point(lat,lon){
 if(Number.isFinite(lat)&&Number.isFinite(lon)&&Math.abs(lat)<=90&&Math.abs(lon)<=180)return {lat,lon};
}
function coords(text,reverse=false){
 const m=pair.exec(text);
 if(m)return reverse?point(+m[2],+m[1]):point(+m[1],+m[2]);
}
function decode(s){try{return decodeURIComponent(s)}catch{return s}}
const normalize=s=>s.replace(/[۰-۹٠-٩]/g,d=>String(d.charCodeAt(0)&15)).replace(/٫/g,'.').replace(/[\u200e\u200f\u202a-\u202e]/g,'');
const hosts=new Set('nshn.ir neshan.org balad.ir maps.app.goo.gl maps.google.com google.com goo.gl waze.com ul.waze.com maps.apple.com yandex.com yandex.ru yandex.eu map.ir osm.org openstreetmap.org 2gis.ir'.split(' '));
function parse(input,depth){
 if(depth>3)return {};
 let url;
 try{url=new URL(input)}catch{return {}}
 const host=url.hostname.replace(/^www\./,''),p=url.searchParams;
 if(url.username||url.password||url.port)return {};
 for(const k of ['url','u','link','text','target','redirect_uri']){
  const value=p.get(k);
  if(value){const child=destination(value,depth+1);if(child.pos||child.link)return child}
 }
 const path=decode(url.pathname),full=decode(url.href);
 if(host.endsWith('waze.com')){
  const to=p.get('to')||'';
  if(to.startsWith('ll.')&&coords(to.slice(3)))return {pos:coords(to.slice(3))};
 }
 const yandex=host.startsWith('yandex.');
 const data=[...full.matchAll(/!3d(-?[\d.]+)!4d(-?[\d.]+)/g)].pop();
 if(data)return {pos:point(+data[1],+data[2])};
 const pin=path.match(/\/(?:marker|point|pin)\/(-?[\d.]+),(-?[\d.]+)/);
 if(pin)return {pos:point(+pin[1],+pin[2])};
 const route=path.match(/\/(?:destination|share|location|place|search|dir)\/(-?[\d.]+,\s*-?[\d.]+)(?:\/|$)/i);
 if(route&&coords(route[1]))return {pos:coords(route[1])};
 if(path.includes('/dir/')){
  const last=path.split('/').filter(v=>v&&!v.startsWith('@')&&!v.startsWith('data=')).pop();
  if(coords(last))return {pos:coords(last)};
 }
 for(const k of ['destination','daddr','destinationCoordinate','coordinate','q','query','location','latlng','pt','rtext','ll','center','point']){
  let raw=p.get(k);if(!raw)continue;
  if(k==='rtext')raw=raw.split('~').pop();
  if(k==='pt')raw=raw.split(',').slice(0,2).join(',');
  const pos=coords(raw,host==='balad.ir'&&k==='destination'||yandex&&k!=='rtext');
  if(pos)return {pos};
  if(['destination','daddr'].includes(k))break;
 }
 for(const [a,b] of [['latitude','longitude'],['lat','lng'],['lat','lon'],['mlat','mlon'],['lat','long'],['latitude','lng']]){
  if(p.get(a)&&p.get(b))return {pos:coords(p.get(a)+','+p.get(b))};
 }
 if(url.protocol==='geo:')return {pos:p.has('q')&&path==='0,0'?undefined:coords(path.split(';')[0])};
 const center=path.match(/^\/maps\/@(-?[\d.]+),(-?[\d.]+)/)||url.hash.match(/^#map=\d+\/(-?[\d.]+)\/(-?[\d.]+)/);
 if(center)return {pos:point(+center[1],+center[2])};
 if(host==='neshan.org'&&path.replace(/\/$/,'')==='/maps'){
  const m=url.hash.match(/^#c([\d.]+)-([\d.]+)-/);
  if(m)return {pos:point(+m[1],+m[2])};
 }
 if(hosts.has(host)&&/^https?:$/.test(url.protocol)){
  url.protocol='https:';
  return {link:url.href};
 }
 return {};
}
export function destination(text,depth=0){
 if(!text||text.length>8192||depth>3)return {};
 const s=normalize(text.trim());
 const pos=coords(s);
 if(pos)return {pos};
 const urls=s.match(/(?:https?:\/\/|geo:|waze:\/\/|google.navigation:|(?:www\.)?(?:nshn\.ir|neshan\.org|balad\.ir|maps\.app\.goo\.gl|maps\.apple\.com|waze\.com)\/)[^\s<>"']+/gi)||[];
 for(let u of urls){
  u=u.replace(/[.،؛!؟]+$/,'');
  const r=parse(/^[\w.]+:/.test(u)?u:'https://'+u,depth);
  if(r.pos||r.link)return r;
 }
 const m=s.replace(/https?:\/\/\S+/gi,'').match(/(?:^|[^\d.-])(-?\d{1,3}\.\d{3,})\s*[,،\s]\s*(-?\d{1,3}\.\d{3,})(?!\d)/);
 return m?{pos:point(+m[1],+m[2])}:{};
}
