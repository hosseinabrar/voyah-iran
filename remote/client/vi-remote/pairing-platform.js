// Display metadata only: a client can spoof it. Never use this for authorization.
export function pairingPlatform(n={}) {
 const ua=n.userAgent||'', platform=n.userAgentData?.platform||n.platform||'';
 if(/iPhone|iPad|iPod/i.test(ua)||(/Mac/i.test(platform)&&n.maxTouchPoints>1))return 'iOS';
 if(/Android/i.test(ua+' '+platform))return 'Android';
 if(/Win/i.test(platform+' '+ua))return 'Windows';
 if(/Mac/i.test(platform+' '+ua))return 'macOS';
 if(/Linux/i.test(platform+' '+ua))return 'Linux';
 return '';
}
