<#
.SYNOPSIS
  Smoke-tests the Windows installers: silent install, PATH + ENTANGLE_* variables
  present, silent uninstall, everything gone again. Used by the "Windows installers"
  CI workflow and runnable locally from an elevated shell.
.PARAMETER Msi
  Path of the MSI built from entangle.wxs.
.PARAMETER Nsis
  Path of the EXE built from entangle.nsi.
.NOTES
  Modifies the real machine/user environment: run it on a throw-away VM or CI runner.
  The per-machine scenarios need an elevated shell.
#>
param(
  [Parameter(Mandatory)][string]$Msi,
  [Parameter(Mandatory)][string]$Nsis
)
$ErrorActionPreference = 'Stop'
$Msi = (Resolve-Path $Msi).Path
$Nsis = (Resolve-Path $Nsis).Path

# Same values for every scenario; the URL exercises the "/" handling of NSIS options.
$values = [ordered]@{
  ENTANGLE_RENDEZVOUS = 'wss://wormhole.example.org/v1'
  ENTANGLE_RELAY      = 'wormhole.example.org:4001'
  ENTANGLE_WORDLIST   = 'fr'
}
$failures = 0

function Read-Registry([string]$Scope, [string]$Name) {
  # Read the registry rather than $env: the test process never sees the changes.
  $path = if ($Scope -eq 'machine') { 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment' } else { 'HKCU:\Environment' }
  (Get-ItemProperty -Path $path -Name $Name -ErrorAction SilentlyContinue).$Name
}

function Assert-State([string]$Label, [string]$Scope, [bool]$Present) {
  foreach ($name in $values.Keys) {
    $actual = Read-Registry $Scope $name
    $expected = if ($Present) { $values[$name] } else { $null }
    if ($actual -ne $expected) {
      Write-Host "FAIL [$Label] $name = '$actual' (expected '$expected')" -ForegroundColor Red
      $script:failures++
    }
  }
  $inPath = (Read-Registry $Scope 'Path') -split ';' | Where-Object { $_ -match '\\entangle\\?$' }
  if ($Present -and -not $inPath) { Write-Host "FAIL [$Label] entangle missing from PATH" -ForegroundColor Red; $script:failures++ }
  if (-not $Present -and $inPath) { Write-Host "FAIL [$Label] entangle still in PATH" -ForegroundColor Red; $script:failures++ }
  if ($failures -eq 0) { Write-Host "ok   [$Label] present=$Present" }
}

function Test-Msi([string]$Scope) {
  $label = "msi/$Scope"
  $props = $values.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" }
  $scopeProps = if ($Scope -eq 'machine') { @('ALLUSERS=1') } else { @('ALLUSERS=""', 'MSIINSTALLPERUSER=1') }
  $p = Start-Process msiexec -Wait -PassThru -ArgumentList (@('/i', "`"$Msi`"", '/qn', "/l*v `"$PWD\msi-$Scope.log`"") + $scopeProps + $props)
  if ($p.ExitCode -ne 0) { Write-Host "FAIL [$label] install exit $($p.ExitCode)" -ForegroundColor Red; $script:failures++; return }
  Assert-State $label $Scope $true
  $p = Start-Process msiexec -Wait -PassThru -ArgumentList '/x', "`"$Msi`"", '/qn'
  if ($p.ExitCode -ne 0) { Write-Host "FAIL [$label] uninstall exit $($p.ExitCode)" -ForegroundColor Red; $script:failures++ }
  Assert-State $label $Scope $false
}

function Test-Nsis([string]$Scope) {
  $label = "nsis/$Scope"
  $mode = if ($Scope -eq 'machine') { '/AllUsers' } else { '/CurrentUser' }
  $p = Start-Process $Nsis -Wait -PassThru -ArgumentList "/S $mode /RENDEZVOUS=`"$($values.ENTANGLE_RENDEZVOUS)`" /RELAY=`"$($values.ENTANGLE_RELAY)`" /WORDLIST=$($values.ENTANGLE_WORDLIST)"
  if ($p.ExitCode -ne 0) { Write-Host "FAIL [$label] install exit $($p.ExitCode)" -ForegroundColor Red; $script:failures++; return }
  Assert-State $label $Scope $true
  $root = if ($Scope -eq 'machine') { 'HKLM' } else { 'HKCU' }
  # makensis produces a 32-bit installer, so on 64-bit Windows its HKLM writes land
  # in the Wow6432Node view: look there too.
  $key = @("${root}:\Software\Microsoft\Windows\CurrentVersion\Uninstall\entangle",
           "${root}:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\entangle") |
    Where-Object { Test-Path $_ } | Select-Object -First 1
  if (-not $key) { Write-Host "FAIL [$label] uninstall registry key not found" -ForegroundColor Red; $script:failures++; return }
  $dir = (Get-ItemProperty $key).InstallLocation
  # "_?=" keeps the uninstaller in place and synchronous (it otherwise copies itself
  # to %TEMP% and returns immediately), so the checks below do not race with it.
  $p = Start-Process "$dir\uninstall.exe" -Wait -PassThru -ArgumentList "/S $mode _?=$dir"
  if ($p.ExitCode -ne 0) { Write-Host "FAIL [$label] uninstall exit $($p.ExitCode)" -ForegroundColor Red; $script:failures++ }
  Remove-Item -Recurse -Force $dir -ErrorAction SilentlyContinue
  Assert-State $label $Scope $false
}

Test-Msi 'user'
Test-Msi 'machine'
Test-Nsis 'user'
Test-Nsis 'machine'

if ($failures -gt 0) { Write-Host "$failures check(s) failed" -ForegroundColor Red; exit 1 }
Write-Host 'All installer checks passed'
