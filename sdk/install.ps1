#requires -Version 7.2
param([Parameter(Mandatory)][string]$Project,
      [ValidateSet('0.13.0','0.20.0')][string]$Version='0.20.0',
      [switch]$Plan)
$ErrorActionPreference='Stop'
$source=if ($Version -eq '0.13.0') {"$PSScriptRoot/compat/$Version"} else {"$PSScriptRoot/RoChain"}
$root=[IO.Path]::GetFullPath($Project,$PWD.Path)
$dest=Join-Path $root "vendor/RoChain/$Version"
$mapping=Join-Path $root "rochain-$Version.project.json"
$files=Get-ChildItem -File -LiteralPath $source -Filter '*.luau'
if ($files.Count -ne 8) {throw 'Incomplete SDK release'}
foreach ($file in $files) {
    $target=Join-Path $dest $file.Name
    if ((Test-Path -LiteralPath $target) -and (Get-FileHash -LiteralPath $target).Hash -ne (Get-FileHash -LiteralPath $file.FullName).Hash) {
        throw "Local SDK edits at $target. Compare before installing."
    }
}
$projectText=@{
    name='RoChainSample'
    tree=@{
        '$className'='DataModel'
        ServerScriptService=@{
            '$className'='ServerScriptService'
            RoChain=@{'$path'="vendor/RoChain/$Version"}
        }
    }
} | ConvertTo-Json -Depth 8
Write-Host "RoChain $Version -> $dest. ServerScriptService only. API v1, development storage."
if ($Plan) {return}
New-Item -ItemType Directory -Path $dest -Force | Out-Null
foreach ($file in $files) {
    $target=Join-Path $dest $file.Name
    if (!(Test-Path -LiteralPath $target)) {Copy-Item -LiteralPath $file.FullName -Destination $target}
}
if (!(Test-Path -LiteralPath $mapping)) {Set-Content -LiteralPath $mapping -Encoding utf8NoBOM -Value $projectText}
Write-Host "Build with rojo build $mapping -o Sample.rbxlx"
