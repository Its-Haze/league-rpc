# league-rpc code map for debugging

Paths are relative to `league-rpc/` unless they start with `../`. Names, not line numbers: grep for them.

## Detection

- lcu-gopher (`../lcu-gopher/client.go`, version pinned in `go.mod`) tries process, then lockfile.
  - `findCredentialsFromProcess` scans for exactly `LeagueClientUx.exe` and parses `--app-port`
    and `--remoting-auth-token` with regexes in `parseProcessOutput`.
  - `findCredentialsFromLockfile` tries `{LeaguePath}\lockfile`, then `C:`..`G:\Riot Games\League of Legends\lockfile`.
  - `checkLCUHealth` GETs `/riotclient/region-locale`; anything but 401/403 passes.
- league-rpc's own "is League running" gate (`internal/process`) checks `LeagueClient.exe` or
  `LeagueClientUx.exe`, names in `internal/daemon/names.go` and `pkg/constants`.
- TFT has its own supervisor (`internal/daemon/tft.go`) that watches the TFT processes in `names.go`,
  then connects to the Riot Client. `internal/riotclient` finds the port and password in the Riot
  Client lockfile. Discord opens when either game's process runs.
- LCU connect config is in `internal/lcu/client.go` (`Connect`). If League runs 45s without an LCU
  connection, the daemon logs a stall warning, and the GUI shows `lcu_stalled`.
- The live game API at `:2999` has no detection of its own: the poller starts only on gameflow
  `InProgress` or `Watching` (`internal/daemon/daemon.go`).

## Endpoints

- LCU websocket subscriptions: `internal/lcu/events.go`. Initial GETs: `internal/lcu/initial.go`.
  Endpoint constants: `pkg/constants/constants.go`.
- Live client calls: `internal/livegame/client.go` (`activeplayer`, `allgamedata`, `playerscores`, `gamestats`).

## TFT client

- `internal/tft/source.go` connects, subscribes and polls. `decode.go` parses presences, party
  messages and sessions. `snapshot.go` merges them into a phase and holds the queue names.
- `internal/tft/matchstats.go` reads health and placement. `catalogue.go` resolves tactician names
  and picks the art.
- `internal/discord/tft.go` builds the presence for every TFT phase.
- `feedPicker` and `feedPriority` in `internal/daemon/tft.go` choose between League and TFT.
- Info log lines: "TFT phase changed", "TFT tactician updated", "Reading Teamfight Tactics from the
  Riot Client". Failed reads of the session and stats file log at debug.

## Champion, skin and chroma

- `internal/livegame/poller.go` `runNormal`: activeplayer riotId, then `FindPlayer` in allgamedata,
  then `Resolver.Resolve`, once per match. It logs "Live game: champion/skin/chroma resolved" at
  info, and failures only at debug. Spectating resolves `allPlayers[0]`. TFT skips resolution.
- `internal/championdata/championdata.go`:
  - The version is DDragon `versions.json[0]`, cached for the process lifetime.
  - Champion JSON comes from DDragon `en_US`, and chromas come from Meraki `champions.json`.
  - `candidateNames` tries the last `_` segment of `rawChampionName`, then the last and
    second-to-last segments of `rawSkinName`.
  - `resolveSkin` matches a Meraki chroma first (`id % 1000`). Next it tries an exact DDragon skin
    `num` without `(`. Last it takes the highest base `num <= skinID`.
- With no `ChampionID`, the in-game phase renders the champ select builder (`internal/discord/mapper.go`).

## Images sent to Discord (`internal/discord/assets.go`)

- Skin tile: DDragon `cdn/img/champion/tiles/{id}_{baseSkin}.jpg`, unversioned. `animatedSkins`
  maps a few to league-assets gifs.
- Profile icon, map icons and TFT tacticians come from Community Dragon `latest`. The TFT client uses
  square art from `loot/companions/`, found by `GetTFTCompanionSquareURLs`, and falls back to the wide
  `loadouts/companions/` icon. Rank and Arena
  emblems come from `Its-Haze/league-assets`.
- Logos come from this repo's `assets/`, guarded by `TestLogoURLsPointAtCommittedAssets`.

## Phase to presence

- `internal/discord/mapper.go` `MapStateToPresence` picks a builder per gameflow phase. The
  builders are in `internal/discord/presence.go`, and the phase strings in `pkg/types/gameflow.go`.
- Hardcoded values a patch can break:
  - Queue ids: `pkg/types/queue.go` and `pkg/constants`. TFT queue names: `internal/tft/snapshot.go`.
  - Custom and practice queue ids: `internal/lcu/events.go`.
  - GameMode strings and map ids: `pkg/types/queue.go`.
  - Mode display names and map icons: `assets.go`.
  - Ranked `queueType` strings: `events.go`.
  - Modes forced to the classic icon: `presence.go`.

## Logging

- `internal/logging/logging.go` writes to `%APPDATA%\league-rpc\logs\league-rpc.log` (5 MB, 2
  backups) and to an in-memory ring that feeds the GUI's log viewer.
- `debug_mode` sets the zerolog level and makes lcu-gopher write per-endpoint files into the same folder.
- Info level: phase changes, champion resolved, rank, icon and companion updates. Debug level:
  every LCU update payload, lobby resolution, resolver failures, and spectate poll failures.

## GUI

- Wails service `cmd/league-rpc-gui/service.go` wraps `internal/app.App`. The generated TS
  bindings are under `frontend/bindings/`.
- Events: `settings:changed`, `status:changed`, `update:changed`, `log:line`.
- `internal/app/status.go` `StatusSnapshot` holds the process, LCU and Discord state, the phase,
  the Discord account link, and `LastSent` presence. The frontend reads it in `frontend/src/hooks/useStatus.ts`.
- Screens are routed in `frontend/src/components/shell/AppShell.tsx`. Debug mode is on the
  Advanced screen, and the log viewer is on Help.
- `App.GetDiagnostics` and `GetRecentLogs` (`internal/app/help.go`) back the Help screen.

## Test fixtures

Recorded LCU JSON exists only for Clash (`internal/lcu/clash_test.go`). Sanitized
TFT payloads are in `internal/tft/source_test.go`. The other tests use inline JSON fakes in `internal/livegame`, `internal/championdata`, `internal/lcu` and `internal/discord`.
