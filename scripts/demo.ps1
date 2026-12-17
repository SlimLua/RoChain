# Runs only from the isolated demo branch of rochain.ps1.
$ErrorActionPreference='Stop'
$keys=(Get-Content -LiteralPath "$work/keys.json" -Raw | ConvertFrom-Json).eco_01
$root="http://127.0.0.1:$env:ROCHAIN_HTTP_PORT"
$server=Start-Process -FilePath $api -ArgumentList serve -WindowStyle Hidden -PassThru -RedirectStandardError "$work/demo.log"
function Invoke-RoChainExample([string]$Role,[string]$Route,[string]$Session,[hashtable]$Fields) {
    $headers=@{'Authorization'="Bearer $($keys.$Role)"; 'X-RoChain-Environment'='development';'X-RoChain-Universe'='1001';'X-RoChain-Server'='sandbox'}
    if($Session){$headers['X-RoChain-Session']=$Session}
    $url="$root/v1/economies/eco_01/$Route"
    if(!$Fields){return Invoke-RestMethod -Uri $url -NoProxy -Headers $headers -MaximumRedirection 0}
    $reply=Invoke-RestMethod -Uri $url -NoProxy -Headers $headers -MaximumRedirection 0 -Method Post -ContentType 'application/json' -Body ($Fields|ConvertTo-Json -Compress)
    if($reply.PSObject.Properties['status'] -and $reply.status -ne 'committed'){throw "Rejected $Route"}
    return $reply
}
try {
    $ready=$false
    for($i=0;$i -lt 40;$i++){
        if($server.HasExited){throw 'Demo server exited'}
        try { $ready=(Invoke-RestMethod -NoProxy "$root/readyz" -TimeoutSec 2).status -eq 'ready' } catch {}
        if($ready){break}
        Start-Sleep -Milliseconds 150
    }
    if(!$ready -or $server.HasExited){throw 'Demo server unavailable'}
    $grant=(Invoke-RoChainExample issuer sessions '' @{userId='1234'}).session
    $item=Invoke-RoChainExample issuer assets/mint/demo_grant $grant @{definitionId='sky_shard';definitionVersion='1';sourceEvent='quest_001';rewardSlot='1'}
    $fund=(Invoke-RoChainExample issuer sessions '' @{userId='5678'}).session
    Invoke-RoChainExample issuer coins/issue/demo_fund $fund @{amount='200'} | Out-Null
    $seller=(Invoke-RoChainExample player sessions '' @{userId='1234'}).session
    $buyer=(Invoke-RoChainExample player sessions '' @{userId='5678'}).session
    $rules=(Invoke-RoChainExample player market/page/read $seller @{view='rules';cursor='0';filter='sky_shard'}).rows | ConvertFrom-Json
    if($rules.exact -or $rules.auctions){throw 'Unexpected feature enabled'}
    $order=@{definition='sky_shard';trait='v1';side='ask';item=$item.instanceId;version=$item.version;ttl='600';price='90';quantity='1';policy=$rules.policy}
    Invoke-RoChainExample player market/place/demo_ask $seller $order | Out-Null
    $order.side='bid'
    $order.item='none'
    $order.version='0'
    $order.price='110'
    Invoke-RoChainExample player market/place/demo_bid $buyer $order | Out-Null
    & $api step eco_01
    if($LASTEXITCODE -ne 0){throw 'Match failed'}
    $a=Invoke-RoChainExample player coins $seller
    $b=Invoke-RoChainExample player coins $buyer
    $inventory=Invoke-RoChainExample player inventory/join $buyer @{cursor='0'}
    if($a.available -ne '90' -or $b.available -ne '110' -or $b.held -ne '0' -or !$inventory.items.Contains($item.instanceId)){throw 'Unexpected demo result'}
    & $api check eco_01
    if($LASTEXITCODE -ne 0){throw 'Demo integrity failed'}
    Write-Host "PASS sky_shard #$($item.serial) sold at 90. Buyer 110 available, 0 held. Seller 90."
} finally {
    if(!$server.HasExited){$server.Kill();$server.WaitForExit()}
    $server.Dispose()
}
