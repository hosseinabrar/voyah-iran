"""Check private build-key access using the host's actual permission model."""
import os,stat,subprocess

def require_private(path):
    mode=path.lstat().st_mode
    if not stat.S_ISREG(mode):raise ValueError('Storage root must be a regular file')
    if os.name!='nt':
        if mode & 0o077:raise ValueError('Storage root must be private (chmod 600)')
        return
    # Windows st_mode does not describe ACL privacy. Inspect DACL instead.
    script=r'''
$ErrorActionPreference='Stop'
$me=[Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$acl=Get-Acl -LiteralPath $env:VI_PRIVATE_BUILD_FILE
$allowed=@($me,'S-1-5-18','S-1-5-32-544')
foreach($rule in $acl.Access) {
 if($rule.AccessControlType -eq 'Allow' -and (($rule.FileSystemRights -band [Security.AccessControl.FileSystemRights]::ReadData) -ne 0)) {
  $sid=$rule.IdentityReference.Translate([Security.Principal.SecurityIdentifier]).Value
  if($sid -notin $allowed){throw 'Storage root is readable by another Windows principal; restrict its ACL.'}
 }
}
'''
    subprocess.run(['powershell','-NoProfile','-NonInteractive','-Command',script],
                   env={**os.environ,'VI_PRIVATE_BUILD_FILE':str(path)},check=True)
