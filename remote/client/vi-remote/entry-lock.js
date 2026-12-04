// Passkey entry is temporarily disabled at the owner's request.
// Keep pairing credentials and the vehicle/SMS authorization checks intact.
import {setEntryUnlocked} from './entry-state.js';
setEntryUnlocked(true);
document.getElementById('entryLock').hidden=true;
const root=document.getElementById('appRoot');
root.hidden=false;
root.inert=false;
await import('./app.js');
