# Shared by Publish and direct TBox builds. Never connects to a vehicle.
$ErrorActionPreference='Stop'
function Update-TBoxToolPath {
    $paths=@("$env:ProgramFiles\Git\cmd", "$env:LOCALAPPDATA\Programs\Git\cmd", "$env:ProgramFiles\Go\bin", "$env:ProgramFiles\LLVM\bin", "$env:LOCALAPPDATA\Programs\Python\Python312", "$env:LOCALAPPDATA\Programs\Python\Python312\Scripts")
    $env:PATH=($paths + @([Environment]::GetEnvironmentVariable('Path','Machine'),[Environment]::GetEnvironmentVariable('Path','User'),$env:PATH)) -join ';'
}
function Install-TBoxTool([string]$Id) {
    if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
        throw 'Automatic tool installation requires Microsoft App Installer (WinGet): https://aka.ms/getwinget . Install it, then run Publish again.'
    }
    Write-Host "Installing build prerequisite: $Id ..."
    & winget install --id $Id --exact --source winget --accept-source-agreements --accept-package-agreements --silent --disable-interactivity | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "Installation of $Id failed (exit $LASTEXITCODE). Check network/admin approval, then run Publish again." }
    Update-TBoxToolPath
}
function Find-TBoxPython([string]$Preferred) {
    $candidates=@()
    if ($Preferred) { $candidates+=,$Preferred }
    $candidates+=@("$env:LOCALAPPDATA\Programs\Python\Python312\python.exe",'python','python3')
    if (Get-Command py -ErrorAction SilentlyContinue) {
        $found=& py -3 -c 'import sys; print(sys.executable)' 2>$null
        if ($LASTEXITCODE -eq 0) { $candidates+=,$found }
    }
    foreach($candidate in $candidates) {
        if (-not (Get-Command $candidate -ErrorAction SilentlyContinue)) { continue }
        if ((Get-Command $candidate).Source -match 'WindowsApps') { continue }
        try {
            $resolved=& $candidate -c 'import sys; assert sys.version_info >= (3,10); print(sys.executable)' 2>$null
            if ($LASTEXITCODE -eq 0 -and $resolved) { return [string]$resolved }
        } catch { }
    }
    return $null
}
function Test-TBoxGit {
    if (-not (Get-Command git -ErrorAction SilentlyContinue)) { return $false }
    & git --version | Out-Host
    return ($LASTEXITCODE -eq 0)
}
function Test-TBoxGo {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) { return $false }
    $version=& go version 2>$null
    return ($LASTEXITCODE -eq 0 -and $version -match 'go(\d+)\.(\d+)' -and ([int]$Matches[1] -gt 1 -or [int]$Matches[2] -ge 25))
}
function Test-TBoxClang {
    if (-not (Get-Command clang -ErrorAction SilentlyContinue)) { return $false }
    $targets=& clang --print-targets 2>$null
    return ($LASTEXITCODE -eq 0 -and (($targets -join "`n") -match 'aarch64'))
}
function Ensure-TBoxTools([string]$PreferredPython) {
    Update-TBoxToolPath
    $python=Find-TBoxPython $PreferredPython
    if (-not $python) { Install-TBoxTool 'Python.Python.3.12'; $python=Find-TBoxPython '' }
    if (-not $python) { throw 'Python installation finished but Python 3.10+ cannot be executed.' }
    if (-not (Test-TBoxGit)) { Install-TBoxTool 'Git.Git' }
    if (-not (Test-TBoxGo)) { Install-TBoxTool 'GoLang.Go' }
    if (-not (Test-TBoxClang)) { Install-TBoxTool 'LLVM.LLVM' }
    if (-not (Test-TBoxGit)) { throw 'Git executable is still unavailable after installation.' }
    if (-not (Test-TBoxGo)) { throw 'Go 1.25+ is still unavailable after installation.' }
    if (-not (Test-TBoxClang)) { throw 'LLVM clang with AArch64 support is still unavailable after installation.' }
    return $python
}
