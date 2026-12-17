param([string]$NSIS="makensis.exe")
$ErrorActionPreference="Stop"
$raiz=(Resolve-Path "$PSScriptRoot\..\..").Path
Push-Location $raiz
try {
  New-Item -Type Directory -Force bin | Out-Null
  npm.cmd --prefix web ci
  if ($LASTEXITCODE) { throw "Dependências do frontend indisponíveis" }
  Set-Location cmd/migratex-desktop
  wails build -m -platform windows/amd64
  if ($LASTEXITCODE) { throw "Falha ao compilar o aplicativo" }
  & $NSIS /INPUTCHARSET UTF8 "$PSScriptRoot\instalar.nsi"
  if ($LASTEXITCODE) { throw "Falha ao compilar o instalador" }
  Get-FileHash "$raiz\bin\MigrateX-Setup-x64.exe"
} finally { Pop-Location }
