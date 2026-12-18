# vm-hide-guest.ps1 — run INSIDE the VM guest, elevated (admin).
# Removes the obvious "this is a VM" traces a game client can see:
# VMware services, VMware registry branding, VMware device friendly-names.
#
#   powershell -ExecutionPolicy Bypass -File vm-hide-guest.ps1

$ErrorActionPreference = "Continue"

# ---- 1. stop + disable telltale VMware services ----
# Keep the SVGA/display driver services (vm3dservice etc.) or 3D breaks.
$kill = @(
    "VMTools",          # tools heartbeat / clipboard / drag-drop
    "VGAuthService",    # alias manager / ticket service
    "vmvss",            # snapshot provider
    "vmhgfs",           # host-guest filesystem
    "VMware CAF Management Amgt Communication Service",
    "VMware CAF Management Amgt Notification Enabler",
    "VMware Physical Disk Helper Service",
    "VMware ResolutionSet",
    "VSS"
)
foreach ($name in $kill) {
    $svc = Get-Service -Name $name -ErrorAction SilentlyContinue
    if ($svc) {
        Stop-Service -Name $name -Force -ErrorAction SilentlyContinue
        Set-Service  -Name $name -StartupType Disabled -ErrorAction SilentlyContinue
        Write-Host "disabled service: $name"
    }
}
# also sweep by display name containing VMware
Get-Service | Where-Object { $_.DisplayName -match "VMware" -and $_.Name -notmatch "vm3d|vmw" } |
    ForEach-Object {
        Stop-Service  -Name $_.Name -Force -ErrorAction SilentlyContinue
        Set-Service   -Name $_.Name -StartupType Disabled -ErrorAction SilentlyContinue
        Write-Host "disabled service: $($_.Name) ($($_.DisplayName))"
    }

# ---- 2. remove VMware branding registry keys ----
foreach ($k in @(
    "HKLM:\SOFTWARE\VMware, Inc.",
    "HKLM:\SOFTWARE\VMware, Inc.\VMware Tools",
    "HKCU:\SOFTWARE\VMware, Inc."
)) {
    if (Test-Path $k) {
        Remove-Item $k -Recurse -Force -ErrorAction SilentlyContinue
        Write-Host "removed key: $k"
    }
}

# ---- 3. rename FriendlyName strings containing "VMware" ----
# These keys are usually owned by SYSTEM; try best-effort.
# For stubborn keys, run this script as SYSTEM (psexec -s -i powershell).
$enumRoots = @(
    "HKLM:\SYSTEM\CurrentControlSet\Enum\PCI",
    "HKLM:\SYSTEM\CurrentControlSet\Enum\SCSI",
    "HKLM:\SYSTEM\CurrentControlSet\Enum\IDE",
    "HKLM:\SYSTEM\CurrentControlSet\Enum\STORAGE",
    "HKLM:\SYSTEM\CurrentControlSet\Enum\SW",
    "HKLM:\SYSTEM\CurrentControlSet\Enum\ROOT"
)
$fakeNames = @{
    "VMware" = $null  # replaced per-device below
}
$renamed = 0
foreach ($root in $enumRoots) {
    if (-not (Test-Path $root)) { continue }
    Get-ChildItem $root -Recurse -ErrorAction SilentlyContinue |
        Where-Object { $_.Property -contains "FriendlyName" } |
        ForEach-Object {
            $fn = (Get-ItemProperty -Path $_.PSPath -Name FriendlyName -ErrorAction SilentlyContinue).FriendlyName
            if ($fn -is [string] -and $fn -match "VMware") {
                $new = $fn -replace "VMware( Virtual)?( SATA| NVMe| SCSI)?", "Intel"
                $new = $new -replace "VMware", "Intel"
                try {
                    Set-ItemProperty -Path $_.PSPath -Name FriendlyName -Value $new -ErrorAction Stop
                    $renamed++
                } catch { }
            }
        }
}
Write-Host "renamed $renamed device FriendlyName entries"

# ---- 4. computer name hint ----
$cn = $env:COMPUTERNAME
if ($cn -match "DESKTOP-|WIN-|VM|VBOX") {
    $newCn = "PC-" + -join ((48..57) + (65..90) | Get-Random -Count 7 | ForEach-Object { [char]$_ })
    Write-Host "consider renaming computer: $cn -> $newCn  (Rename-Computer -NewName $newCn)"
}

Write-Host ""
Write-Host "done. Reboot the VM, then:"
Write-Host "  1. run DarkStorySessions.exe (it elevates itself)"
Write-Host "  2. set a fresh MAC in the slot card (Random -> use it)"
Write-Host "  3. add a WireGuard tunnel if this VM needs its own public IP"
