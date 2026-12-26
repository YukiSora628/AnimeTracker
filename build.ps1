param([ValidateSet('Desktop', 'Server', 'All')][string]$Target = 'Desktop')
$ErrorActionPreference='Stop'
$previousOS = $env:GOOS
$previousArch = $env:GOARCH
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
    $env:GOOS='windows'
    $env:GOARCH='amd64'
    go test -count=1 ./...
    if($LASTEXITCODE){throw 'Tests failed'}
    New-Item -ItemType Directory -Path release -Force | Out-Null
    if ($Target -ne 'Server') {
        go build -trimpath -ldflags="-s -w -H=windowsgui" -o release/AnimeTracker.exe ./cmd/desktop
        if($LASTEXITCODE){throw 'Windows build failed'}
        Get-Item release/AnimeTracker.exe
    }
    if ($Target -ne 'Desktop') {
        $env:GOOS='linux'
        go vet ./...
        if($LASTEXITCODE){throw 'Linux vet failed'}
        go build -trimpath -ldflags="-s -w" -o release/animetracker ./cmd/server
        if($LASTEXITCODE){throw 'Linux build failed'}
        Get-Item release/animetracker
    }
} finally {
    $env:GOOS=$previousOS
    $env:GOARCH=$previousArch
    Pop-Location
}
