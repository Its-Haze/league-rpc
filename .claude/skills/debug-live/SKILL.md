---
name: debug-live
description: Debug League RPC against the live League or TFT client, game and Discord. Use when Haze reports league-rpc misbehaving - wrong or missing champion, skin, chroma, tactician or image in Discord, presence vanished or stuck, a mode or queue shown wrong, the app not detecting League or TFT, the wrong game showing when both are open, something broken after a League patch, a GUI glitch, or a pasted league-rpc log.
---

# Debug live

Post-patch breakage almost always means Riot changed something the app reads. The job is to find
the **disagreement**: the first place where what Riot exposes, what our code computes, and what
Discord shows stop matching. Map of the code: [code-map.md](code-map.md).

## Permissions

- GET requests against the LCU, the Riot Client API and `127.0.0.1:2999` run freely.
- Any POST, PUT, PATCH or DELETE to them waits for Haze's OK, unless he granted writes for this
  session. A session grant lasts until the session ends.
- Captured payloads go to the session scratchpad, never into this skill folder or the repo. They
  hold the puuid, Riot ID and server IP.
- Lockfile and `--remoting-auth-token` values stay out of chat and files. The probes print ports only.

## 1. Probe all three layers

Run both from `league-rpc/`, while the bug is reproducing if possible:

```powershell
& .claude/skills/debug-live/scripts/probe.ps1                       # raw Riot state + app log tail
go run ./.claude/skills/debug-live/probe/main.go                    # our own detection and resolution
```

`probe.ps1` takes `-Lcu`, `-RiotClient` and `-Live` lists of extra GET paths, `-Out <scratch dir>`
to save raw JSON, and `-LogLines N`. The Go probe runs the real `lcu-gopher` connect,
`internal/livegame` and `internal/championdata` with a fresh cache, then HEADs the skin tile URL.
Its closing `Failed to read WebSocket message: use of closed network connection` is lcu-gopher
logging its own normal disconnect; ignore it.

Done when you can name the layer where the values first diverge:

| Riot raw (probe.ps1) | Our code (Go probe) | App log / Discord | Where the bug is |
|---|---|---|---|
| wrong or missing | wrong | wrong | Riot changed or removed the source; find the new field or endpoint |
| right | wrong or FAIL | wrong | our parsing, detection, or a CDN (DDragon, Meraki) lagging the patch |
| right | right | wrong | the running app: stale cache, old build, or state handling; restart or reproduce in a dev build |
| right | right | right in log, wrong in Discord | image URL 404, payload shape, or Discord itself; check ground truth |

The Go probe covers League only. For TFT, compare `probe.ps1` with the app log instead, using the
table in [TFT](#tft).

## 2. Follow the branch

- **New skin or chroma wrong.** The resolver's DDragon version is cached for the process lifetime,
  so a running app keeps the pre-patch version. Compare the Go probe (fresh cache) against the app
  log. Chromas come from Meraki, which can lag a patch by days. A tile URL that 404s while the name
  resolves means DDragon has not published the tile yet.
- **New champion missing.** `Resolve` fails, the failure logs only at debug, and presence falls back
  to the champ select builder. Check the candidate names derived from `rawChampionName` and
  `rawSkinName` against DDragon's champion id.
- **Discord shows the app icon instead of our image, or flickers between them.** The app icon is
  Discord's fallback for a `large_image` it dropped, not something we sent. Discord's reply to
  `SET_ACTIVITY` echoes the stored assets: a URL it accepted comes back as `mp:external/...`, and a
  dropped one is missing. Discord 2.0 drops URL images when sends come fast, which is why the
  heartbeat is slow (ADR-0001 amendment). Check the send rate in a debug log before anything else.
  A test program that dials `internal/discord/ipc` with the app id settles it. Ask Haze before
  running one, because it makes his profile flicker. Stop the app first: a second sender skews
  every measurement.
- **Presence swaps between ours and Riot's own card.** Riot's has the round League icon and party
  size. GET `/lol-chat/v1/is-discord-linked`: while it is `true`, the Riot Client publishes over its
  own connection to Discord, which we cannot filter. Unlinking the Riot account stops it.
- **Presence stuck on an earlier phase.** Compare the LCU phase with the app's. lcu-gopher runs
  every handler in its own goroutine, so a handler that makes a request before storing its value can
  overwrite a newer one. No "champion/skin/chroma resolved" log line and no connection from the app
  to port 2999 mean the live game poller never started.
- **Mode, queue or map shown wrong.** Look for the new `gameMode`, queue id or map id in the
  hardcoded lists named in code-map.md. Unknown modes render their raw string.
- **League not detected.** Compare process names and command-line flags in `probe.ps1` with what
  lcu-gopher scans for. A renamed process or flag is an lcu-gopher fix.
- **Mode moved to its own app.** Riot ships these as separate Riot Client products with no LCU.
  `probe.ps1` lists them under Riot Client sessions. TFT is the precedent: read ADR-0007, then
  `internal/tft`.
- **Image blurry in Discord.** Discord fits the whole picture into a small box, then stretches it to
  fill a square slot. A wide picture loses most of its height that way. Send square art.
- **Wrong game shown with League and TFT open.** The busiest phase wins, and a tie goes to the client
  that connected last. Compare both phases in the app log with `feedPriority` in
  `internal/daemon/tft.go`.
- **GUI wrong.** Screenshot the running app with computer use. Read the status bridge
  (`internal/app/status.go`) for what the backend believes, and run `cd frontend; npm test`.

### TFT

The TFT client has no LCU, opens no port and has nothing on 2999. Find the fact that is wrong, then
check its source:

| Fact | Source | How to check |
|---|---|---|
| In a match or not | Riot Client `/product-session/v1/external-sessions`, phase `Gameplay` or `Idle` | `probe.ps1` prints it |
| Queue, party size, match start, rank, away | Own `teamfighttactics` entry in `/chat/v4/presences`: base64 `packedData` and `private` | `probe.ps1 -RiotClient /chat/v4/presences -Out <scratch dir>` |
| Lobby or queue, queue start, tactician | `parties/v1/notifications/tft` messages on the websocket event `OnJsonApiEvent_riot-messaging-service_v1_message` | Only arrives on a change. A GET for past ones returns 404 |
| Health, placement | `%LOCALAPPDATA%\TFT\Saved\Logs\TFTEoGStats.json`, our line matched on puuid | Read the file during a match |
| Tactician name and art | Community Dragon `companions.json`, `contentId` equals the id in the party message | Look the id up |

- **Wrong tactician after a restart** is expected: the app shows the last match's one until the next
  party message. Swapping tacticians or changing the party fixes it. A queue shown as a lobby after a
  restart has the same cause.
- **Queue shows as plain "Teamfight Tactics".** Riot sends only the queue id. Add the id and its name
  to `queueNames` in `internal/tft/snapshot.go`; Community Dragon's `queues.json` has the names.
- **No health or placement.** Riot doesn't document the stats file, so check first that it still
  exists and still has `ffaStanding`, `health` and `companionContentId`. A file written before the
  match started, or one from the match that just ended, is ignored on purpose.
- **Old tactician art, or blurry.** The app checks for square art with a HEAD request and falls back to
  the wide icon. Some tacticians have no square art yet.
- **Solo modes such as Tocker's Trials show no stats on purpose.** Their file lists one player, always
  first, and `health` counts lives. These modes have no planning timer, so the file can be one life
  behind for minutes.
- **Health or placement behind the screen.** The game writes the file when a fight starts, so a loss
  shows up only when the next fight does, about 30 seconds later in ranked. Before the first round
  `ffaStanding` is -1, which means no placement yet.
- **Rank missing.** Presence carries tier and division but no LP. It said `UNRANKED,,` during
  placements while the TFT lobby already showed a tier, and restarting TFT didn't change that.
  Hyper Roll and Double Up never show a rank.
- Player level, stage, round and LP have no source. Don't go looking for them again without a new lead.

## 3. Debug logging when info lines are not enough

The app log is JSON lines at `%APPDATA%\league-rpc\logs\league-rpc.log`. The default level is info.
Ask Haze before turning debug on. Then flip the "Debug mode" toggle on the GUI's Advanced screen
with computer use, or ask him to click it. The GUI applies it live. A hand edit of `config.json`
applies only after a restart, and the GUI can overwrite it, so never edit the file while the app
runs. lcu-gopher's per-endpoint debug files only start on the next LCU connect. Turn debug mode off
again when done.

## 4. Reproduce in a dev build

The installed release never picks up code changes. To check a fix live:

1. Ask Haze: stop the installed app and start a dev build? Each run needs its own yes.
2. On yes, stop `league-rpc.exe` and start the build in a visible Terminal tab: `task dev` for GUI
   changes, `go run ./cmd/league-rpc` for daemon-only changes (console logs, faster).
3. Reproduce, then stop the dev build and tell Haze to relaunch the installed app.

Only one instance may hold the Discord connection, so never run a dev build beside the installed one.

## 5. Fix and verify

- Fixes in league-rpc: add a test with the captured payload shape (sanitized: no puuid, Riot ID or
  IP), then `go test ./...` and `gofmt -l .`.
- Fixes in lcu-gopher: edit and test in `../lcu-gopher/`, then stop. Tagging a release and bumping
  `go.mod` wait for Haze's OK.
- Verified means probe, app log and Discord agree. For Discord, the backend's last sent payload is
  `LastSent` in the status bridge; whether the image actually renders needs a computer-use
  screenshot of Haze's Discord profile.
