$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try {
    if(Test-Path '.tools\go\bin\go.exe') {
        $env:PATH="$PSScriptRoot\.tools\go\bin;$env:PATH"
        $env:GOMODCACHE="$PSScriptRoot\.tools\mods"
        $env:GOCACHE="$PSScriptRoot\.tools\gocache"
    }
    if(Test-Path '.tools\node-dir.txt'){
        $nodeDir=(Get-Content -LiteralPath '.tools\node-dir.txt' -Raw).Trim()
        if(Test-Path -LiteralPath (Join-Path $nodeDir 'node.exe')){
            $env:PATH="$nodeDir;$env:PATH"
        }
    }
    $env:CGO_ENABLED='0'
    Push-Location web
    try{
        if(!(Test-Path 'node_modules\.bin\vite.cmd')){
            npm.cmd ci --no-audit --no-fund
            if($LASTEXITCODE){throw 'npm ci failed'}
        }
        npm.cmd run build
        if($LASTEXITCODE){throw 'UI build failed'}
    } finally {Pop-Location}
    go test -count=1 .
    if($LASTEXITCODE){throw 'Tests failed'}
    New-Item -ItemType Directory -Path release -Force | Out-Null
    go build -trimpath -ldflags="-s -w -H=windowsgui" -o release/AnimeTracker.exe .
    if($LASTEXITCODE){throw 'Go build failed'}
    Get-Item release/AnimeTracker.exe
}finally{Pop-Location}
