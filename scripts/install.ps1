& {
    $ErrorActionPreference = 'Stop'

    $architecture = $env:PROCESSOR_ARCHITEW6432
    if (-not $architecture) {
        $architecture = $env:PROCESSOR_ARCHITECTURE
    }
    $arch = switch ($architecture) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        'x86' { '386' }
        default { throw "Unsupported CPU architecture: $architecture" }
    }

    $govmRoot = $env:GOVM_HOME
    if (-not $govmRoot) {
        $govmRoot = Join-Path $env:USERPROFILE '.govm'
    }
    $govmRoot = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($govmRoot)
    $binDir = Join-Path $govmRoot 'bin'
    $workDir = Join-Path $binDir ('.govm-install-' + [guid]::NewGuid())
    [void][IO.Directory]::CreateDirectory($workDir)

    try {
        $releaseUrl = 'https://github.com/serious-snow/govm/releases/latest/download'
        $asset = "govm_windows_$arch.zip"
        $archive = Join-Path $workDir $asset
        $checksums = Join-Path $workDir 'checksums.txt'
        Invoke-WebRequest -UseBasicParsing -Uri "$releaseUrl/$asset" -OutFile $archive
        Invoke-WebRequest -UseBasicParsing -Uri "$releaseUrl/checksums.txt" -OutFile $checksums

        $pattern = '^([0-9a-f]{64})\s+' + [regex]::Escape($asset) + '$'
        $entry = Select-String -LiteralPath $checksums -Pattern $pattern | Select-Object -First 1
        $actual = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash
        if (-not $entry -or $entry.Matches[0].Groups[1].Value -ne $actual) {
            throw "SHA-256 verification failed for $asset"
        }

        Expand-Archive -LiteralPath $archive -DestinationPath $workDir
        $staged = Join-Path $workDir 'govm.exe'
        $target = Join-Path $binDir 'govm.exe'
        if ([IO.File]::Exists($target)) {
            [IO.File]::Replace($staged, $target, (Join-Path $workDir 'govm.exe.old'))
        } else {
            [IO.File]::Move($staged, $target)
        }
        Write-Host "Installed govm at $target"
        $goCommand = Get-Command go -ErrorAction SilentlyContinue
        if ($null -eq $goCommand -or $goCommand.Source -ne (Join-Path $binDir 'go.exe')) {
            $quotedPath = $target.Replace("'", "''")
            Write-Host 'Run this command to configure PATH.'
            Write-Host "  & '$quotedPath' setup"
            Write-Host 'Then open a new terminal and run govm --version.'
        }
    } finally {
        Remove-Item -LiteralPath $workDir -Recurse -Force
    }
}
