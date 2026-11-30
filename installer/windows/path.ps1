# Add or remove a directory in the PATH of the machine or the current user.
# Edits the registry directly so %VARS% already in PATH are preserved
# (REG_EXPAND_SZ) and nothing is truncated.
param(
  [Parameter(Mandatory)][ValidateSet('add', 'remove')][string]$Action,
  [Parameter(Mandatory)][ValidateSet('machine', 'user')][string]$Scope,
  [Parameter(Mandatory)][string]$Dir
)
$ErrorActionPreference = 'Stop'
$Dir = $Dir.TrimEnd('\')

if ($Scope -eq 'machine') {
  $key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('SYSTEM\CurrentControlSet\Control\Session Manager\Environment', $true)
} else {
  $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
}
$current = [string]$key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
$parts = @($current -split ';' | Where-Object { $_ -ne '' })
$others = @($parts | Where-Object { $_.TrimEnd('\') -ine $Dir })

if ($Action -eq 'add') { $new = $others + $Dir } else { $new = $others }
$key.SetValue('Path', ($new -join ';'), [Microsoft.Win32.RegistryValueKind]::ExpandString)
$key.Close()

# Tell running programs (Explorer, new terminals) to reload the environment.
Add-Type -Namespace Win32 -Name Native -MemberDefinition @'
[System.Runtime.InteropServices.DllImport("user32.dll", SetLastError=true, CharSet=System.Runtime.InteropServices.CharSet.Auto)]
public static extern System.IntPtr SendMessageTimeout(System.IntPtr hWnd, uint Msg, System.UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out System.UIntPtr lpdwResult);
'@
$r = [UIntPtr]::Zero
[void][Win32.Native]::SendMessageTimeout([IntPtr]0xffff, 0x1A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$r)
