import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const {destination}=await import('data:text/javascript;base64,'+readFileSync(new URL('../destination.js',import.meta.url)).toString('base64'));
for(const s of [
 'https://maps.google.com/?q=35.7,51.4','https://www.google.com/maps/dir/?api=1&destination=35.7%2C51.4',
 'https://www.google.com/maps/place/test/@34,52,10z/data=!3d35.7!4d51.4',
 'https://waze.com/ul?ll=35.7%2C51.4&navigate=yes','https://maps.apple.com/?ll=35.7,51.4&q=name',
 'https://neshan.org/maps/routing/car/destination/35.7,51.4#c36-52-12z',
 'https://balad.ir/directions/driving?destination=51.4%2C35.7','https://balad.ir/location?latitude=35.7&longitude=51.4',
 'https://t.me/share/url?url=https%3A%2F%2Fmaps.google.com%2F%3Fq%3D35.7%2C51.4',
 'https://l.instagram.com/?u=https%3A%2F%2Fwaze.com%2Ful%3Fll%3D35.7%252C51.4',
 'https://wa.me/?text=35.7%2C51.4','https://ble.ir/share?lat=35.7&lng=51.4',
 'geo:0,0?q=35.7,51.4','۳۵٫۷، ۵۱٫۴','https://yandex.com/maps/?ll=51.4,35.7',
 'https://www.openstreetmap.org/#map=11/35.7/51.4'
])assert.deepEqual(destination(s).pos,{lat:35.7,lon:51.4},s);
for(const s of ['https://maps.app.goo.gl/abc','nshn.ir/rbvHQdQxMjdc','https://balad.ir/p/abc'])assert(destination(s).link);
for(const s of ['https://instagram.com/p/xyz','geo:93,20','https://evil.invalid/x','https://t.me/private/42','https://www.google.com/maps/place/x/@35.7,51.4,10z'])assert(!destination(s).pos);
console.log('PASS destination formats');
