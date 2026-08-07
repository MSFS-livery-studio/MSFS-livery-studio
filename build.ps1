$ErrorActionPreference = 'Stop'

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$Build = Join-Path $Root 'build'
$Dist = Join-Path $Root 'dist'
$Profiles = Join-Path $Root 'Profiles'
$ProfileZip = Join-Path $Build 'a380x_profile.zip'
$Payload = Join-Path $Build 'payload.exe'
$AppOut = Join-Path $Dist 'MSFS Livery Studio.exe'
$SetupOut = Join-Path $Dist 'MSFS_Livery_Studio_Setup_v0.5.0.exe'

Write-Host 'MSFS Livery Studio build' -ForegroundColor Cyan
Write-Host '------------------------' -ForegroundColor DarkGray

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Go was not found in PATH. Install Go 1.22 or newer first.'
}

if (-not (Test-Path (Join-Path $Profiles 'A380X\profile.json'))) {
    throw 'Profiles\A380X\profile.json was not found.'
}

New-Item -ItemType Directory -Force -Path $Build | Out-Null
New-Item -ItemType Directory -Force -Path $Dist | Out-Null

Remove-Item $ProfileZip -Force -ErrorAction SilentlyContinue
Remove-Item $Payload -Force -ErrorAction SilentlyContinue
Remove-Item $AppOut -Force -ErrorAction SilentlyContinue
Remove-Item $SetupOut -Force -ErrorAction SilentlyContinue

Write-Host '[1/4] Creating A380X profile package...'
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory($Profiles, $ProfileZip, [System.IO.Compression.CompressionLevel]::Optimal, $false)

Push-Location $Root
try {
    Write-Host '[2/4] Building application...'
    & go build -trimpath -ldflags '-s -w -H=windowsgui' -o $Payload main.go tools.go surface_v050.go
    if ($LASTEXITCODE -ne 0) { throw 'Application build failed.' }

    Copy-Item $Payload $AppOut -Force

    Write-Host '[3/4] Building graphical installer...'
    & go build -trimpath -ldflags '-s -w -H=windowsgui' -o $SetupOut installer.go
    if ($LASTEXITCODE -ne 0) { throw 'Installer build failed.' }

    Write-Host '[4/4] Calculating SHA-256...'
    $hashes = @(
        (Get-FileHash $AppOut -Algorithm SHA256),
        (Get-FileHash $SetupOut -Algorithm SHA256)
    )
    $hashes | ForEach-Object { "$($_.Hash)  $([System.IO.Path]::GetFileName($_.Path))" } |
        Set-Content -Encoding ASCII (Join-Path $Dist 'SHA256SUMS.txt')
}
finally {
    Pop-Location
}

Write-Host ''
Write-Host 'Build completed.' -ForegroundColor Green
Write-Host "Application: $AppOut"
Write-Host "Installer:   $SetupOut"
Write-Host "Checksums:   $(Join-Path $Dist 'SHA256SUMS.txt')"
