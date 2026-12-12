# Read-only snapshot of what Riot exposes right now, independent of league-rpc's own code.
# Usage: probe.ps1 [-Lcu <path>] [-RiotClient <path>] [-Live <path>] [-Out <dir>] [-LogLines N]
param(
    [string[]]$Lcu = @(),
    [string[]]$RiotClient = @(),
    [string[]]$Live = @(),
    [string]$Out = '',
    [int]$LogLines = 25
)
$ErrorActionPreference = 'Continue'

function Get-Basic($pw) {
    @{ Authorization = 'Basic ' + [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("riot:$pw")) }
}

function Invoke-Probe($label, $base, $path, $headers) {
    try {
        $r = Invoke-WebRequest -Uri "$base$path" -Headers $headers -SkipCertificateCheck -TimeoutSec 5 -SkipHttpErrorCheck
        $body = $r.Content
        if ($Out) {
            New-Item -ItemType Directory -Force $Out | Out-Null
            $name = ($label + $path) -replace '[^\w\-]+', '_'
            Set-Content -Path (Join-Path $Out "$name.json") -Value $body
        }
        $short = if ($body.Length -gt 600) { $body.Substring(0, 600) + '...' } else { $body }
        "  GET $path -> $($r.StatusCode) $short"
    } catch { "  GET $path -> ERROR $($_.Exception.Message)" }
}

"== processes"
$names = 'LeagueClient', 'LeagueClientUx', 'League of Legends', 'RiotClientServices', 'TFTClient', 'TFTClient-Win64-Shipping', 'league-rpc', 'Discord'
foreach ($p in Get-CimInstance Win32_Process | Where-Object { $names -contains [IO.Path]::GetFileNameWithoutExtension($_.Name) }) {
    $cl = $p.CommandLine
    $flags = if ($cl) { (($cl | Select-String -AllMatches -Pattern '--(app-port|install-directory|region|locale|product)=.+?(?="|\s--|$)').Matches.Value -join ' ') } else { '<cmdline unreadable>' }
    "  {0,-28} pid={1,-6} {2}" -f $p.Name, $p.ProcessId, $(if ($p.Name -match 'LeagueClientUx|RiotClientServices') { $flags } else { $p.ExecutablePath })
}

"`n== LCU (League client)"
$lcuCreds = $null
$ux = Get-CimInstance Win32_Process -Filter "Name='LeagueClientUx.exe'" | Select-Object -First 1
if ($ux.CommandLine -match '--app-port=(\d+)' ) {
    $port = $Matches[1]
    if ($ux.CommandLine -match '--remoting-auth-token=([\w-]+)') { $lcuCreds = @{ port = $port; pw = $Matches[1]; src = 'process cmdline' } }
}
if (-not $lcuCreds) {
    foreach ($d in 'C', 'D', 'E', 'F', 'G') {
        $lf = "${d}:\Riot Games\League of Legends\lockfile"
        if (Test-Path $lf) { $f = (Get-Content $lf).Split(':'); $lcuCreds = @{ port = $f[2]; pw = $f[3]; src = $lf }; break }
    }
}
if ($lcuCreds) {
    "  credentials from $($lcuCreds.src), port $($lcuCreds.port)"
    $h = Get-Basic $lcuCreds.pw
    $base = "https://127.0.0.1:$($lcuCreds.port)"
    $paths = @('/riotclient/region-locale', '/lol-gameflow/v1/gameflow-phase', '/lol-summoner/v1/current-summoner', '/lol-lobby/v2/lobby', '/lol-gameflow/v1/session') + $Lcu
    foreach ($p in $paths) { Invoke-Probe 'lcu' $base $p $h }
} else { "  no LeagueClientUx credentials (client closed, or split product like TFT)" }

"`n== Riot Client"
$rcLock = Join-Path $env:LOCALAPPDATA 'Riot Games\Riot Client\Config\lockfile'
if (Test-Path $rcLock) {
    $f = (Get-Content $rcLock).Split(':')
    $h = Get-Basic $f[3]
    $base = "https://127.0.0.1:$($f[2])"
    try {
        $s = Invoke-RestMethod "$base/product-session/v1/external-sessions" -Headers $h -SkipCertificateCheck -TimeoutSec 5
        foreach ($k in $s.PSObject.Properties) { "  session productId={0} patchline={1} phase={2} version={3}" -f $k.Value.productId, $k.Value.patchlineId, $k.Value.phase, $k.Value.version }
    } catch { "  external-sessions ERROR $($_.Exception.Message)" }
    foreach ($p in $RiotClient) { Invoke-Probe 'riotclient' $base $p $h }
} else { "  no Riot Client lockfile" }

"`n== live client (2999)"
try {
    $g = Invoke-RestMethod 'https://127.0.0.1:2999/liveclientdata/allgamedata' -SkipCertificateCheck -TimeoutSec 3
    "  gameMode={0} map={1} gameTime={2:0}s" -f $g.gameData.gameMode, $g.gameData.mapNumber, $g.gameData.gameTime
    "  activePlayer riotId={0}" -f $g.activePlayer.riotId
    foreach ($pl in $g.allPlayers | Where-Object { $_.riotId -eq $g.activePlayer.riotId }) {
        "  me: championName={0} raw={1} skinID={2} skinName={3} rawSkin={4}" -f $pl.championName, $pl.rawChampionName, $pl.skinID, $pl.skinName, $pl.rawSkinName
    }
    if ($Out) { New-Item -ItemType Directory -Force $Out | Out-Null; $g | ConvertTo-Json -Depth 8 | Set-Content (Join-Path $Out 'live_allgamedata.json') }
} catch { "  not reachable (only exists during InProgress/Watching): $($_.Exception.Message)" }
foreach ($p in $Live) { Invoke-Probe 'live' 'https://127.0.0.1:2999' $p @{} }

"`n== league-rpc"
$cfgPath = Join-Path $env:APPDATA 'league-rpc\config.json'
if (Test-Path $cfgPath) {
    $c = Get-Content $cfgPath -Raw | ConvertFrom-Json
    "  config schema_version={0} debug_mode={1} discord_app_id={2}" -f $c.schema_version, $c.advanced.debug_mode, $c.discord_app_id
}
$log = Join-Path $env:APPDATA 'league-rpc\logs\league-rpc.log'
if (Test-Path $log) {
    "  last $LogLines log lines ($log):"
    Get-Content $log -Tail $LogLines | ForEach-Object { "    $_" }
}
