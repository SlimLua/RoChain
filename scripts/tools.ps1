# Project-local, Windows x64. Only use a download after verifying its pinned digest.
function Get-RoChainArchive($Url, $Path, $Sha256) {
    if (!(Test-Path -LiteralPath $Path) -or (Get-FileHash -LiteralPath $Path).Hash -ne $Sha256) {
        Write-Host "Downloading $Url"
        curl.exe --fail --silent --show-error --location --retry 2 --output $Path $Url
        if ($LASTEXITCODE -ne 0) { throw "Download failed for $Url" }
    }
    if ((Get-FileHash -LiteralPath $Path).Hash -ne $Sha256) { throw "Digest mismatch for $Path" }
}

function Expand-RoChainArchive($Archive, $Destination, [string[]]$Entries = @()) {
    New-Item -ItemType Directory -Force -Path $Destination | Out-Null
    tar.exe -xf $Archive -C $Destination @Entries
    if ($LASTEXITCODE -ne 0) { throw "Extraction failed for $Archive" }
}

function Initialize-RoChainTools($Cache) {
    $goRoot = "$Cache\go1.27.5"
    $pgRoot = "$Cache\pg17.12"
    if (!(Test-Path "$goRoot\.complete")) {
        Get-RoChainArchive 'https://go.dev/dl/go1.27.5.windows-amd64.zip' "$Cache\go.zip" 'd32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847'
        Expand-RoChainArchive "$Cache\go.zip" $goRoot
        New-Item -ItemType File "$goRoot\.complete" | Out-Null
    }
    if (!(Test-Path "$pgRoot\.complete")) {
        Get-RoChainArchive 'https://repo.maven.apache.org/maven2/io/zonky/test/postgres/embedded-postgres-binaries-windows-amd64/17.12.0/embedded-postgres-binaries-windows-amd64-17.12.0.jar' "$Cache\pg.jar" 'bebadbe868ed53adb1c12033a381e41005915205ea9fedaa2349f5467fa7016b'
        Expand-RoChainArchive "$Cache\pg.jar" $Cache 'postgres-windows-x86_64.txz'
        Expand-RoChainArchive "$Cache\postgres-windows-x86_64.txz" $pgRoot
        New-Item -ItemType File "$pgRoot\.complete" | Out-Null
    }
    $env:GOTOOLCHAIN = 'local'
    $env:GOROOT = "$goRoot\go"
    $env:PATH = "$env:GOROOT\bin;$pgRoot\bin;$env:PATH"
    go.exe version
    if ($LASTEXITCODE -ne 0) { throw 'Go unavailable' }
    postgres.exe --version
    if ($LASTEXITCODE -ne 0) { throw 'PostgreSQL unavailable' }
}
