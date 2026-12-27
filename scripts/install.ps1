# Installs or updates Falcon Panel as a service. Usage, in PowerShell:
#   irm URL/install.ps1 | iex
#   & ([scriptblock]::Create((irm URL/install.ps1))) -Join CODE
# The release script fills in the address.
param([string]$Join = "", [switch]$Yes)
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue" # the progress bar makes downloads very slow
$from = if ($env:FALCON_FROM) { $env:FALCON_FROM } else { "@RELEASE@" }
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

if (-not [Environment]::Is64BitOperatingSystem) { throw "Falcon needs a 64-bit Windows." }
$name = "falcon-windows-amd64.exe"
$dir = Join-Path ([IO.Path]::GetTempPath()) ("falcon-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $dir | Out-Null
$exe = Join-Path $dir "falcon.exe"
Write-Host "Mengunduh Falcon / Downloading Falcon"
Invoke-WebRequest -UseBasicParsing "$from/$name" -OutFile $exe
Invoke-WebRequest -UseBasicParsing "$from/checksums.txt" -OutFile (Join-Path $dir "checksums.txt")
$line = Get-Content (Join-Path $dir "checksums.txt") | Where-Object { ($_ -split '\s+')[1].TrimStart('*') -eq $name }
$want = if ($line) { ($line -split '\s+')[0] } else { "" }
if (-not $want -or (Get-FileHash $exe -Algorithm SHA256).Hash -ne $want) {
    Remove-Item -Recurse -Force $dir
    throw "Unduhan rusak, coba lagi. / The download is damaged; try again."
}
$list = @("install")
if ($Join) { $list += @("--join", $Join) }
if ($Yes) { $list += "--yes" }
# Falcon asks for administrator rights itself and goes on in a new window.
& $exe @list
