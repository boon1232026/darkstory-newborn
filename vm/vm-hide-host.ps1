# vm-hide-host.ps1 — run on the VMware Workstation HOST (Windows machine).
# Patches a VM's .vmx so the guest looks less like a virtual machine.
# The VM must be POWERED OFF before running this.
#
#   powershell -ExecutionPolicy Bypass -File vm-hide-host.ps1 -VmxPath "D:\VMs\DSVM1\DSVM1.vmx"

param(
    [Parameter(Mandatory = $true)][string]$VmxPath
)

if (-not (Test-Path $VmxPath)) {
    Write-Error "vmx not found: $VmxPath"
    exit 1
}

# ---- hide hypervisor signature ----
$hideKeys = [ordered]@{
    # don't expose the hypervisor CPUID leaf in the guest
    "hypervisor.cpuid.v0"               = '"FALSE"'
    # close the VMware backdoor channel used by tools / detection
    "monitor_control.restrict_backdoor" = '"TRUE"'
    # kill the tools' pointer/version handshakes
    "isolation.tools.getPtrLocation.disable" = '"TRUE"'
    "isolation.tools.setPtrLocation.disable" = '"TRUE"'
    "isolation.tools.setVersion.disable"     = '"TRUE"'
    "isolation.tools.getVersion.disable"     = '"TRUE"'
    "isolation.tools.setPriorPointer.disable"= '"TRUE"'
    # present host CPU features more directly
    "mks.gl.allowBlacklistedDrivers"      = '"TRUE"'
}

# ---- MAC: pick a real-vendor OUI, NOT a VMware prefix ----
# VMware OUIs: 00:0C:29 / 00:50:56 / 00:05:69 -> must avoid.
$ouis = @(
    "3C:52:82",  # Intel
    "F4:8C:50",  # Intel
    "00:E0:4C",  # Realtek
    "AC:22:0B",  # Intel
    "A8:A1:59",  # ASRock / generic NIC look
    "D8:CB:8A"   # Micro-Star
)
$oui = $ouis | Get-Random
$rand = (0..2 | ForEach-Object { "{0:X2}" -f (Get-Random -Max 256) }) -join ":"
$mac = "$oui`:$rand"

$hideKeys["ethernet0.addressType"]      = '"static"'
$hideKeys["ethernet0.generatedAddress"] = $null   # remove
$hideKeys["ethernet0.checkMACAddress"]  = '"FALSE"'
$hideKeys["ethernet0.address"]          = '"' + $mac + '"'

# ---- disk model strings ("VMware Virtual ..." is a classic tell) ----
foreach ($bus in @("scsi0:0", "sata0:0", "nvme0:0")) {
    $hideKeys["$bus.vendorID"]  = '"INTEL"'
    $hideKeys["$bus.productID"] = '"SSD 660P SERIES"'
}

$raw = Get-Content $VmxPath -Raw

foreach ($k in $hideKeys.Keys) {
    $pattern = '(?m)^\s*' + [regex]::Escape($k) + '\s*=.*$'
    if ($hideKeys[$k] -eq $null) {
        $raw = $raw -replace $pattern, ''          # delete key
    } elseif ($raw -match $pattern) {
        $raw = $raw -replace $pattern, "$k = $($hideKeys[$k])"
    } else {
        $raw += "`n$k = $($hideKeys[$k])"
    }
}

# IMPORTANT: do NOT set SMBIOS.reflectHost = TRUE.
# It copies the host's SMBIOS into the guest -> the guest's game would get
# the SAME deviceUniqueIdentifier as the host -> same fingerprint, useless.
# We want each VM to keep its own generated SMBIOS so it looks like a
# separate physical machine.

Set-Content $VmxPath $raw -Encoding ASCII

Write-Host "patched: $VmxPath"
Write-Host "guest MAC set to $mac (non-VMware OUI $oui)"
Write-Host ""
Write-Host "NOTE: inside the guest also run vm-hide-guest.ps1 as admin."
Write-Host "NOTE: do NOT install VMware Tools; if already installed, keep the"
Write-Host "      SVGA/display driver but the guest script disables the tools"
Write-Host "      services that scream 'VM'."
