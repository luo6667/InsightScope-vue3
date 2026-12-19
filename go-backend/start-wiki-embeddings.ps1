param(
    [string]$Python = 'python',
    [string]$ModelDirectory = (Join-Path $PSScriptRoot '.local/semantic-demo')
)

$ErrorActionPreference = 'Stop'
$model = 'BAAI/bge-small-zh-v1.5'
$healthUrl = 'http://127.0.0.1:18765/health'
$directory = (Resolve-Path -LiteralPath $ModelDirectory).Path
$interpreter = (Get-Command $Python -CommandType Application).Source
foreach ($file in @('tokenizer.json', 'verified-model.onnx', 'deps')) {
    if (-not (Test-Path -LiteralPath (Join-Path $directory $file))) {
        throw "Missing Wiki embedding model asset: $file"
    }
}

$existing = try { Invoke-RestMethod -Uri $healthUrl -TimeoutSec 1 } catch { $null }
if ($existing.model -ne $model) {
    $log = Join-Path $PSScriptRoot '.local/logs'
    $null = New-Item -ItemType Directory -Path $log -Force
    $script = Join-Path $PSScriptRoot 'scripts/wiki_embeddings.py'
    $process = Start-Process -FilePath $interpreter `
        -ArgumentList @('-B', ('"{0}"' -f $script), '--model-dir', ('"{0}"' -f $directory)) `
        -WorkingDirectory $PSScriptRoot -WindowStyle Hidden -PassThru `
        -RedirectStandardOutput (Join-Path $log 'wiki-embeddings.out.log') `
        -RedirectStandardError (Join-Path $log 'wiki-embeddings.err.log')
    $ready = $false
    try {
        for ($attempt = 0; $attempt -lt 30 -and -not $process.HasExited; $attempt++) {
            try {
                $response = Invoke-RestMethod -Uri $healthUrl -TimeoutSec 1
                if ($response.model -eq $model) { $ready = $true; break }
            } catch {}
            Start-Sleep -Milliseconds 300
        }
        if (-not $ready) { throw 'Wiki embedding service did not start. See .local/logs/wiki-embeddings.err.log.' }
        Set-Content -LiteralPath (Join-Path $log 'wiki-embeddings.pid') -Value $process.Id
    } finally {
        if (-not $ready -and -not $process.HasExited) { Stop-Process -Id $process.Id }
    }
}

@{ python = $interpreter; modelDirectory = $directory } | ConvertTo-Json |
    Set-Content -Encoding UTF8 -LiteralPath (Join-Path $PSScriptRoot '.local/wiki-embeddings.json')
$env:WIKI_LOCAL_EMBEDDINGS = '1'
Write-Host "Wiki embedding service ready: $model"
