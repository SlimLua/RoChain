$ownerFile = Join-Path $PSScriptRoot '..\.local\explorer.dpapi'
function Open-RoChainExplorer {
    if (!(Test-Path -LiteralPath $ownerFile)) { throw 'Start RoChain with .\rochain.ps1 dev first.' }
    $secret = Get-Content -LiteralPath $ownerFile -Raw | ConvertTo-SecureString
    $key = [Convert]::FromHexString((ConvertFrom-SecureString $secret -AsPlainText))
    $stamp = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds().ToString()
    $sig = [Convert]::ToHexString([Security.Cryptography.HMACSHA256]::HashData($key,[Text.Encoding]::ASCII.GetBytes($stamp)))
    Start-Process "http://127.0.0.1:18742/rochain/admin#$stamp.$sig"
}
