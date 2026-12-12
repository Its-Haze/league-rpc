# The TFT client is a second presence source, read through the Riot Client

**Status**: accepted

Riot moved Teamfight Tactics out of the League client into its own Riot Client product. While it runs there is no League process, no LCU and no live game API on port 2999. The TFT client opens no local port of its own, so everything the app used for TFT stopped working at once.

The Daemon now runs a second source next to the LCU one. `internal/tft` reads the TFT client and `internal/riotclient` is the connection to the Riot Client's local API. Each source writes its own `State`, so neither can overwrite the other's phase or queue.

**What each fact comes from**:

- Whether a match is running comes from the Riot Client's product session phase.
- Queue, party size, match start, availability and rank come from the player's own chat presence.
- The difference between a lobby and a queue, the queue's start time and the equipped tactician come from the party messages the Riot Client relays. They can only be received, never fetched, so an app started mid-session has to wait for the next one.
- Health and placement come from `TFTEoGStats.json`, which the TFT client rewrites in its log folder during a match. Riot doesn't document the file. If it changes or disappears, the app loses those two values and nothing else.
- Tactician names and art come from Community Dragon.

Player level, stage, round and LP have no source any more. `{level}` stays a valid token in TFT text and renders empty, so old custom text keeps working.

**Which game shows**: the connected client in the busiest phase wins. A match beats a queue or champ select, which beats a lobby, which beats an idle client. On a tie, the client that connected last wins. A client that would show nothing, such as an idle one with "show in client" off, ranks below everything, so hiding one idle client never hides the other.

**Settings**: TFT has its own settings and text, separate from League's. The config migration copies a user's existing choices into them, so customized text and toggles carry over. The one change is the old default in-game line, which showed the level and now shows health and placement.

**Discord application**: Discord ties the name on a profile to the application a connection was opened as, so each game can have its own. A blank TFT application means it uses League's. Each presence carries the application it belongs to, and `discord.Client` keeps one connection open per application it has shown. An idle connection shows nothing. Switching games clears the old one and sends on the new one.

Reconnecting on every switch was rejected because Discord throttles new connections: after a few in quick succession the next handshake can wait more than 20 seconds. A switch that still hits this gives up after a short wait and leaves the retry to the Connection Supervisor, so a slow handshake never blocks presence updates.

**Considered options**: teaching `lcu-gopher` about TFT, rejected because that library is built around the League client's process, lockfile and API, and the TFT client has none of them. A module shared with Valorant RPC, rejected for now: the two apps copy the Riot Client connection, and it is small enough that a shared module would cost more than it saves. Riot's public web API, which has LP, rejected because it needs an API key and a server to keep it on.

**Consequences**: this amends [0003](0003-discord-connection-gated-by-league.md), so either game's process now opens the Discord connection. The Riot Client answers its API with no game open, so the TFT source checks for the TFT process before it connects. After a restart the app shows the tactician from the last match until the next party message arrives, which can be out of date.
