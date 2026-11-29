#requires -Version 5.1
# Run in an elevated PowerShell window as the SAME Windows user that owns the
# current PulseRMM agent. The current enrollment is preserved without printing it.
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][ValidatePattern('^[0-9a-f]{16}$')][string]$DeviceId,
    [Parameter(Mandatory = $true)][ValidatePattern('^https://')][string]$ServerOrigin
)
$ErrorActionPreference = 'Stop'
$expectedHash = '694424ecfec872e429bb48981a6fd70cd1ce845e4b341419804b421448c17242'
$origin = [uri]$ServerOrigin
if (-not $origin.IsAbsoluteUri -or $origin.Scheme -ne 'https' -or $origin.UserInfo -or $origin.Query -or $origin.Fragment -or $origin.AbsolutePath -notin @('', '/')) {
    throw 'ServerOrigin must be a trusted HTTPS origin, such as https://rmm.example.com.'
}
$authority = $origin.GetLeftPart([System.UriPartial]::Authority)
$serverUrl = $authority.Replace('https://', 'wss://') + '/ws/agent'
$baseUrl = $authority + '/downloads/base?os=windows&arch=amd64'
$taskName = 'PulseRMM-Admin'
$oldBinary = Join-Path $env:LOCALAPPDATA 'PulseRMM\rmm-agent.exe'
$oldTokenFile = Join-Path $env:APPDATA 'pulse-rmm-token.txt'
$baseBinary = Join-Path $PSScriptRoot 'rmm-agent-windows-amd64.exe'
$installDir = Join-Path $env:ProgramFiles 'PulseRMM'
$newBinary = Join-Path $installDir 'rmm-agent.exe'
$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$systemTokenFile = Join-Path $env:SystemRoot 'System32\config\systemprofile\AppData\Roaming\pulse-rmm-token.txt'

function Protect-Directory([string]$Path) {
    New-Item -ItemType Directory -Path $Path -Force | Out-Null
    & icacls.exe $Path /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Could not protect $Path" }
}

function Read-EnrollmentFooter([string]$Path) {
    [byte[]]$bytes = [IO.File]::ReadAllBytes($Path)
    [byte[]]$magic = [Text.Encoding]::ASCII.GetBytes('__PULSE_RMM_FOOTER__')
    if ($bytes.Length -lt ($magic.Length + 4)) { throw 'Current agent has no enrollment footer.' }
    for ($i = 0; $i -lt $magic.Length; $i++) {
        if ($bytes[$bytes.Length - $magic.Length + $i] -ne $magic[$i]) {
            throw 'Current agent has no enrollment footer. Stop to preserve its registration.'
        }
    }
    $lengthOffset = $bytes.Length - $magic.Length - 4
    [int]$payloadLength = [BitConverter]::ToUInt32($bytes, $lengthOffset)
    if ($payloadLength -lt 3 -or $payloadLength -gt 65536 -or $payloadLength -gt $lengthOffset) {
        throw 'Current agent enrollment footer is invalid.'
    }
    $start = $lengthOffset - $payloadLength
    [byte[]]$footer = New-Object byte[] ($bytes.Length - $start)
    [Array]::Copy($bytes, $start, $footer, 0, $footer.Length)
    $payload = [Text.Encoding]::UTF8.GetString($bytes, $start, $payloadLength)
    $parts = $payload.Split([char]'|')
    if ($parts.Length -lt 2 -or [string]::IsNullOrWhiteSpace($parts[1])) {
        throw 'Current agent enrollment token is missing.'
    }
    return @{ Footer = $footer; Token = $parts[1] }
}

$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$principal = New-Object Security.Principal.WindowsPrincipal($identity)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Open PowerShell as Administrator under the same user who runs the existing agent.'
}
if (-not (Test-Path -LiteralPath $oldBinary -PathType Leaf)) {
    throw "Existing user agent not found at $oldBinary. Stop and identify its original account."
}
if (Test-Path -LiteralPath $newBinary) { throw 'Administrator agent is already installed; no changes made.' }
if (Get-ScheduledTask -TaskName $taskName -ErrorAction SilentlyContinue) {
    throw 'Administrator task already exists; no changes made.'
}
$runValue = (Get-ItemProperty -Path $runKey -Name PulseRMM -ErrorAction SilentlyContinue).PulseRMM
if ([string]::IsNullOrWhiteSpace($runValue) -or $runValue -notlike "*$oldBinary*") {
    throw 'The current user PulseRMM startup entry does not match the existing binary; no changes made.'
}
$oldProcesses = @(Get-CimInstance Win32_Process -Filter "Name = 'rmm-agent.exe'" |
    Where-Object { $_.ExecutablePath -ieq $oldBinary })
if ($oldProcesses.Count -ne 1) {
    throw "Expected one agent process for this user; found $($oldProcesses.Count). No changes made."
}
$enrollment = Read-EnrollmentFooter $oldBinary
$token = $enrollment.Token
if (Test-Path -LiteralPath $oldTokenFile) {
    $token = [IO.File]::ReadAllText($oldTokenFile).Trim()
}
if ($token -match '[\r\n]' -or $token.Length -lt 16 -or $token.Length -gt 256) {
    throw 'Existing enrollment token is invalid; no changes made.'
}
if ((Test-Path -LiteralPath $systemTokenFile) -and
    ([IO.File]::ReadAllText($systemTokenFile).Trim() -ne $token)) {
    throw 'SYSTEM already has a different PulseRMM registration. Stop to avoid replacing it.'
}

# Validate TLS trust, WebSocket reachability and the existing device token first.
$socket = [System.Net.WebSockets.ClientWebSocket]::new()
$socket.Options.SetRequestHeader('X-Agent-Secret', $token)
$socket.Options.SetRequestHeader('X-Agent-Token', $token)
$cancel = [Threading.CancellationTokenSource]::new([TimeSpan]::FromSeconds(12))
try {
    $socket.ConnectAsync([uri]$serverUrl, $cancel.Token).GetAwaiter().GetResult()
    if ($socket.State -ne [System.Net.WebSockets.WebSocketState]::Open) {
        throw 'WSS endpoint did not accept the existing enrollment.'
    }
} finally {
    $socket.Dispose()
    $cancel.Dispose()
}

$backup = Join-Path $env:ProgramData ('PulseRMM\MigrationBackups\' + (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ'))
Protect-Directory $backup
if (-not (Test-Path -LiteralPath $baseBinary -PathType Leaf)) {
    $baseBinary = Join-Path $backup 'rmm-agent-windows-amd64.exe'
    Invoke-WebRequest -UseBasicParsing -Uri $baseUrl -OutFile $baseBinary -TimeoutSec 30
}
if ((Get-Item -LiteralPath $baseBinary).Length -gt 20MB -or
    (Get-FileHash -LiteralPath $baseBinary -Algorithm SHA256).Hash.ToLowerInvariant() -ne $expectedHash) {
    throw 'Downloaded Windows agent does not match the pinned release hash.'
}
Copy-Item -LiteralPath $oldBinary -Destination (Join-Path $backup 'rmm-agent.previous.exe')
if (Test-Path -LiteralPath $oldTokenFile) {
    Copy-Item -LiteralPath $oldTokenFile -Destination (Join-Path $backup 'pulse-rmm-token.previous')
}
[IO.File]::WriteAllText((Join-Path $backup 'user-run-value.txt'), $runValue, [Text.UTF8Encoding]::new($false))
Write-Host "Protected backup created at $backup"

$oldStopped = $false
$taskCreated = $false
try {
    Protect-Directory $installDir
    $tempBinary = Join-Path $backup 'rmm-agent.new.exe'
    $output = [IO.File]::Create($tempBinary)
    try {
        $sourceStream = [IO.File]::OpenRead($baseBinary)
        try { $sourceStream.CopyTo($output) } finally { $sourceStream.Dispose() }
        $output.Write($enrollment.Footer, 0, $enrollment.Footer.Length)
    } finally { $output.Dispose() }
    Copy-Item -LiteralPath $tempBinary -Destination $newBinary
    $systemDir = Split-Path -Parent $systemTokenFile
    New-Item -ItemType Directory -Path $systemDir -Force | Out-Null
    [IO.File]::WriteAllText($systemTokenFile, $token, [Text.UTF8Encoding]::new($false))
    Remove-ItemProperty -Path $runKey -Name PulseRMM
    $oldStopped = $true
    foreach ($process in $oldProcesses) { Stop-Process -Id $process.ProcessId -Force }
    $action = New-ScheduledTaskAction -Execute $newBinary -Argument "-admin-management -device-id=$DeviceId -server=$serverUrl"
    $trigger = New-ScheduledTaskTrigger -AtStartup
    $taskPrincipal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew
    Register-ScheduledTask -TaskName $taskName -Action $action -Trigger $trigger -Principal $taskPrincipal -Settings $settings | Out-Null
    $taskCreated = $true
    Start-ScheduledTask -TaskName $taskName
    Start-Sleep -Seconds 10
    $adminProcess = @(Get-CimInstance Win32_Process -Filter "Name = 'rmm-agent.exe'" |
        Where-Object { $_.ExecutablePath -ieq $newBinary })
    if ($adminProcess.Count -ne 1) { throw 'SYSTEM agent process did not start.' }
    $owner = Invoke-CimMethod -InputObject $adminProcess[0] -MethodName GetOwner
    if ($owner.User -ne 'SYSTEM') { throw 'New agent is not running as SYSTEM.' }
    Write-Host 'PulseRMM administrator agent is running as SYSTEM over the verified WSS endpoint.'
    Write-Host 'Confirm this device shows management / administrator and a fresh heartbeat in PulseRMM.'
} catch {
    if ($taskCreated) {
        Stop-ScheduledTask -TaskName $taskName -ErrorAction SilentlyContinue
        Unregister-ScheduledTask -TaskName $taskName -Confirm:$false -ErrorAction SilentlyContinue
    }
    @(Get-CimInstance Win32_Process -Filter "Name = 'rmm-agent.exe'" -ErrorAction SilentlyContinue |
        Where-Object { $_.ExecutablePath -ieq $newBinary }) |
        ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
    New-ItemProperty -Path $runKey -Name PulseRMM -Value $runValue -PropertyType String -Force | Out-Null
    $remainingOld = @(Get-CimInstance Win32_Process -Filter "Name = 'rmm-agent.exe'" -ErrorAction SilentlyContinue |
        Where-Object { $_.ExecutablePath -ieq $oldBinary })
    if ($oldStopped -and $remainingOld.Count -eq 0) {
        Start-Process -FilePath $oldBinary -ArgumentList '-daemon'
    }
    Write-Warning 'Migration failed; the original user startup entry and agent were restored. Review the protected backup.'
    throw
}
