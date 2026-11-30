# Installe zix (Windows) : irm @SITE_URL@/install.ps1 | iex
# Variables : $env:ZIX_INSTALL_DIR (défaut %LOCALAPPDATA%\zix), $env:ZIX_BASE.
$ErrorActionPreference = "Stop"
$fr = (Get-UICulture).Name -like "fr*"
function M($f, $e) { if ($fr) { $f } else { $e } }
$base = if ($env:ZIX_BASE) { $env:ZIX_BASE } else { "@SITE_URL@" }
$dest = if ($env:ZIX_INSTALL_DIR) { $env:ZIX_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "zix" }
$file = "zix-windows-amd64.exe"

New-Item -ItemType Directory -Force -Path $dest | Out-Null
$exe = Join-Path $dest "zix.exe"
$tmp = Join-Path ([IO.Path]::GetTempPath()) $file
Write-Host (M "Téléchargement de $file…" "Downloading $file…")
Invoke-WebRequest -UseBasicParsing "$base/dl/$file" -OutFile $tmp
$sums = (Invoke-WebRequest -UseBasicParsing "$base/dl/SHA256SUMS").Content
$want = ($sums -split "`n" | Where-Object { $_ -match " $file$" } | ForEach-Object { ($_ -split " ")[0] })
$got = (Get-FileHash -Algorithm SHA256 $tmp).Hash.ToLower()
if (-not $want -or $want.Trim() -ne $got) {
	Remove-Item $tmp
	throw (M "zix : empreinte SHA-256 incorrecte, installation annulée" "zix: wrong SHA-256 fingerprint, installation cancelled")
}
Move-Item -Force $tmp $exe

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (($userPath -split ";") -notcontains $dest) {
	[Environment]::SetEnvironmentVariable("Path", "$userPath;$dest", "User")
	$env:Path = "$env:Path;$dest"
	Write-Host (M "$dest ajouté au PATH (ouvre un nouveau terminal)." "$dest added to PATH (open a new terminal).")
}
$v = & $exe -version
Write-Host (M "Installé : $exe ($v)" "Installed: $exe ($v)")
Write-Host ""
Write-Host (M "Modes : zix prog.zix (interpréteur), zix -vm prog.zix (machine virtuelle)," "Modes: zix prog.zix (interpreter), zix -vm prog.zix (virtual machine),")
Write-Host (M "        zix -build prog.zix -o prog.exe (exécutable, demande Go 1.23+)." "       zix -build prog.zix -o prog.exe (executable, needs Go 1.23+).")
Write-Host (M "Le mode C (-build -c) n'est pas disponible sous Windows (utiliser WSL)." "The C mode (-build -c) is not available on Windows (use WSL).")
