let pending;
export function loadMap(){
 if(window.L)return Promise.resolve();
 return pending??=new Promise((resolve,reject)=>{let s=document.createElement('script');s.src='https://static.neshan.org/sdk/leaflet/v1.9.4/neshan-sdk/v1.0.8/index.js';const timer=setTimeout(()=>{s.remove();reject(Error('map timeout'))},12000);s.onload=()=>{clearTimeout(timer);resolve()};s.onerror=()=>{clearTimeout(timer);s.remove();reject(Error('map'))};document.head.append(s)}).finally(()=>{pending=null});
}
