# Installe zix (Windows) : irm @SITE_URL@/install.ps1 | iex
# Variables : $env:ZIX_INSTALL_DIR (défaut %LOCALAPPDATA%\zix), $env:ZIX_BASE.
$ErrorActionPreference = "Stop"
$base = if ($env:ZIX_BASE) { $env:ZIX_BASE } else { "@SITE_URL@" }
$dest = if ($env:ZIX_INSTALL_DIR) { $env:ZIX_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "zix" }
$file = "zix-windows-amd64.exe"

New-Item -ItemType Directory -Force -Path $dest | Out-Null
$exe = Join-Path $dest "zix.exe"
$tmp = Join-Path ([IO.Path]::GetTempPath()) $file
Write-Host "Téléchargement de $file…"
Invoke-WebRequest -UseBasicParsing "$base/dl/$file" -OutFile $tmp
$sums = (Invoke-WebRequest -UseBasicParsing "$base/dl/SHA256SUMS").Content
$want = ($sums -split "`n" | Where-Object { $_ -match " $file$" } | ForEach-Object { ($_ -split " ")[0] })
$got = (Get-FileHash -Algorithm SHA256 $tmp).Hash.ToLower()
if (-not $want -or $want.Trim() -ne $got) {
	Remove-Item $tmp
	throw "zix : empreinte SHA-256 incorrecte, installation annulée"
}
Move-Item -Force $tmp $exe

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (($userPath -split ";") -notcontains $dest) {
	[Environment]::SetEnvironmentVariable("Path", "$userPath;$dest", "User")
	$env:Path = "$env:Path;$dest"
	Write-Host "$dest ajouté au PATH (ouvre un nouveau terminal)."
}
Write-Host "Installé : $exe ($(& $exe -version))"
Write-Host ""
Write-Host "Modes : zix prog.zix (interpréteur), zix -vm prog.zix (machine virtuelle),"
Write-Host "        zix -build prog.zix -o prog.exe (exécutable, demande Go 1.23+)."
Write-Host "Le mode C (-build -c) n'est pas disponible sous Windows (utiliser WSL)."
