package discord

import (
	"strconv"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/presence/template"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/constants"
	"github.com/its-haze/league-rpc/pkg/types"
)

// queueDisplayName resolves the queue name shown as details, falling all
// the way back to "League of Legends" so Discord never gets an empty string.
func queueDisplayName(st *state.State) string {
	if name := st.GetQueueName(); name != "" {
		return name
	}
	if name := FormatGameModeName(st.GameMode); name != "" {
		return name
	}
	return "League of Legends"
}

// BuildInClientPresence builds RPC data for when the player is idle in the client
func BuildInClientPresence(st *state.State, cfg *config.Config) *RPCData {
	emoji := ""
	if cfg.Presence.ShowEmojis {
		emoji = availabilityEmoji(st.Availability)
	}

	details, stateText := renderPresenceText(cfg, template.ContextInClient, map[string]string{
		"emoji":        emoji,
		"availability": string(st.Availability),
	})

	rpc := &RPCData{
		LargeImage: leagueMainImage(st, cfg),
		LargeText:  "In Client",
		SmallImage: leagueLogo(cfg),
		SmallText:  constants.SmallText,
		Details:    details,
		State:      stateText,
		Start:      st.ApplicationStartTime,
	}
	applyBadge(rpc, cfg.Display.Badge, cfg)
	return rpc
}

// BuildInLobbyPresence builds RPC data for when the player is in a lobby
func BuildInLobbyPresence(st *state.State, cfg *config.Config) *RPCData {
	largeImage := leagueMainImage(st, cfg)
	largeText := FormatGameModeName(st.GameMode)
	smallImage := GetMapIconURL(st.MapID)
	smallText := constants.SmallText
	showsRank := false

	// Rank known: swap the tooltip for the credit line, small image/text for
	// the rank emblem/tier.
	if cfg.Display.Default.ShowRank {
		rankEmblemURL, rankText := getRankForQueue(st, st.QueueID)
		if rankEmblemURL != "" {
			largeText = constants.SmallText
			smallImage = rankEmblemURL
			smallText = rankText
			showsRank = true
		}
	}

	// BRAWL/League Classic force the classic icon regardless of rank.
	if isForcedClassicIconMode(st.GameMode) {
		smallImage = leagueLogo(cfg)
		showsRank = false
	}

	details, lobbyState := renderPresenceText(cfg, template.ContextLobby, map[string]string{
		"queue":       queueDisplayName(st),
		"players":     strconv.Itoa(st.Players),
		"max_players": strconv.Itoa(st.MaxPlayers),
	})

	rpc := &RPCData{
		LargeImage: largeImage,
		LargeText:  largeText,
		SmallImage: smallImage,
		SmallText:  smallText,
		Details:    details,
		State:      lobbyState,
		Start:      st.ApplicationStartTime,
	}
	if !showsRank {
		applyBadge(rpc, cfg.Display.Badge, cfg)
	}
	return rpc
}

// BuildInCustomLobbyPresence builds RPC data for custom games and the practice tool.
func BuildInCustomLobbyPresence(st *state.State, cfg *config.Config) *RPCData {
	largeImage := leagueMainImage(st, cfg)
	largeText := FormatGameModeName(st.GameMode)
	smallImage := GetMapIconURL(st.MapID)
	smallText := constants.SmallText

	details, lobbyState := renderPresenceText(cfg, template.ContextCustomLobby, map[string]string{
		"queue":       queueDisplayName(st),
		"players":     strconv.Itoa(st.Players),
		"max_players": strconv.Itoa(st.MaxPlayers),
	})

	rpc := &RPCData{
		LargeImage: largeImage,
		LargeText:  largeText,
		SmallImage: smallImage,
		SmallText:  smallText,
		Details:    details,
		State:      lobbyState,
		Start:      st.ApplicationStartTime,
	}
	applyBadge(rpc, cfg.Display.Badge, cfg)
	return rpc
}

// BuildInQueuePresence builds RPC data for when the player is in matchmaking queue
func BuildInQueuePresence(st *state.State, cfg *config.Config) *RPCData {
	largeImage := leagueMainImage(st, cfg)
	largeText := FormatGameModeName(st.GameMode)
	smallImage := GetMapIconURL(st.MapID)
	smallText := constants.SmallText
	showsRank := false

	// Rank known: swap the tooltip for the credit line, small image/text for
	// the rank emblem/tier.
	if cfg.Display.Default.ShowRank {
		rankEmblemURL, rankText := getRankForQueue(st, st.QueueID)
		if rankEmblemURL != "" {
			largeText = constants.SmallText
			smallImage = rankEmblemURL
			smallText = rankText
			showsRank = true
		}
	}

	// BRAWL/League Classic force the classic icon regardless of rank.
	if isForcedClassicIconMode(st.GameMode) {
		smallImage = leagueLogo(cfg)
		showsRank = false
	}

	details, queueState := renderPresenceText(cfg, template.ContextQueue, map[string]string{
		"queue": queueDisplayName(st),
	})

	rpc := &RPCData{
		LargeImage: largeImage,
		LargeText:  largeText,
		SmallImage: smallImage,
		SmallText:  smallText,
		Details:    details,
		State:      queueState,
		Start:      time.Now().Unix(), // Start timer from now for queue time
	}
	if !showsRank {
		applyBadge(rpc, cfg.Display.Badge, cfg)
	}
	return rpc
}

// BuildInChampSelectPresence builds RPC data for champion selection phase
func BuildInChampSelectPresence(st *state.State, cfg *config.Config) *RPCData {
	largeImage := leagueMainImage(st, cfg)
	largeText := FormatGameModeName(st.GameMode)
	smallImage := GetMapIconURL(st.MapID)
	smallText := constants.SmallText
	showsRank := false

	// Rank known: swap the tooltip for the credit line, small image/text for
	// the rank emblem/tier.
	if cfg.Display.Default.ShowRank {
		rankEmblemURL, rankText := getRankForQueue(st, st.QueueID)
		if rankEmblemURL != "" {
			largeText = constants.SmallText
			smallImage = rankEmblemURL
			smallText = rankText
			showsRank = true
		}
	}

	// BRAWL/League Classic force the classic icon regardless of rank.
	if isForcedClassicIconMode(st.GameMode) {
		smallImage = leagueLogo(cfg)
		showsRank = false
	}

	details, stateText := renderPresenceText(cfg, template.ContextChampSelect, map[string]string{
		"queue": queueDisplayName(st),
		"mode":  FormatGameModeName(st.GameMode),
	})

	rpc := &RPCData{
		LargeImage: largeImage,
		LargeText:  largeText,
		SmallImage: smallImage,
		SmallText:  smallText,
		Details:    details,
		State:      stateText,
		Start:      time.Now().Unix(), // Start timer from now
	}
	if !showsRank {
		applyBadge(rpc, cfg.Display.Badge, cfg)
	}
	return rpc
}

// BuildInGamePresence builds RPC data for when the player is in an active game
func BuildInGamePresence(st *state.State, cfg *config.Config) *RPCData {
	// Large image: Champion skin
	largeImage := GetChampionSkinURL(st.ChampionID, st.SkinID)
	largeText := FormatSkinName(st.ChampionName, st.SkinName, st.ChromaName)

	// Small image: Rank emblem or League logo
	smallImage := leagueLogo(cfg)
	smallText := constants.SmallText
	showsRank := false

	// Show rank emblem if enabled. Unlike Lobby/Queue/ChampSelect, largeText
	// stays the skin name here rather than swapping to the credit line.
	if cfg.Display.Default.ShowRank {
		rankEmblemURL, rankText := getRankForQueue(st, st.QueueID)
		if rankEmblemURL != "" {
			smallImage = rankEmblemURL
			smallText = rankText
			showsRank = true
		}
	}

	if isForcedClassicIconMode(st.GameMode) {
		smallImage = leagueLogo(cfg)
		showsRank = false
	}

	// Mode-specific stat line, empty when stats are hidden. Arena and Swarm
	// show level and gold; everything else shows KDA and CS.
	stats := ""
	if cfg.Display.Default.ShowStats {
		switch st.GameMode {
		case types.GameModeArena:
			stats = FormatArenaStats(st.Kills, st.Deaths, st.Assists, st.Level, st.Gold)
		case types.GameModeSwarm:
			stats = FormatSwarmStats(st.CreepScore, st.Level, st.Gold)
		default:
			stats = FormatKDA(st.Kills, st.Deaths, st.Assists, st.CreepScore)
		}
	}

	details, gameState := renderPresenceText(cfg, template.ContextInGame, map[string]string{
		"queue":    queueDisplayName(st),
		"mode":     FormatGameModeName(st.GameMode),
		"stats":    stats,
		"champion": st.ChampionName,
		"skin":     FormatSkinName(st.ChampionName, st.SkinName, st.ChromaName),
	})

	// Loading screen: GameStartTime isn't resolved yet, so fall back to now.
	start := st.GameStartTime
	if start == 0 {
		start = time.Now().Unix()
	}

	rpc := &RPCData{
		LargeImage: largeImage,
		LargeText:  largeText,
		SmallImage: smallImage,
		SmallText:  smallText,
		Details:    details,
		State:      gameState,
		Start:      start,
	}
	if !showsRank {
		applyBadge(rpc, cfg.Display.Badge, cfg)
	}
	return rpc
}

// BuildSpectatingPresence builds RPC data for when the player is spectating
func BuildSpectatingPresence(st *state.State, cfg *config.Config) *RPCData {
	largeImage := GetLeagueLogoLargeURL()
	switch {
	case st.ChampionID != "":
		largeImage = GetChampionSkinURL(st.ChampionID, st.SkinID)
	case st.MapID != 0:
		largeImage = GetMapIconURL(st.MapID)
	}

	// Loading screen: GameStartTime isn't resolved yet, so fall back to now.
	start := st.GameStartTime
	if start == 0 {
		start = time.Now().Unix()
	}

	details, stateText := renderPresenceText(cfg, template.ContextSpectating, map[string]string{
		"mode":  FormatGameModeName(st.GameMode),
		"queue": queueDisplayName(st),
	})
	// Discord rejects an empty details string; before the first spectate poll
	// resolves the mode there may be nothing to show.
	if details == "" {
		details = "League of Legends"
	}

	rpc := &RPCData{
		LargeImage: largeImage,
		LargeText:  "Spectating",
		SmallImage: leagueLogo(cfg),
		SmallText:  constants.SmallText,
		Details:    details,
		State:      stateText,
		Start:      start,
	}
	applyBadge(rpc, cfg.Display.Badge, cfg)
	return rpc
}

// BuildLaunchingPresence builds the "launching" placeholder, with a
// randomly picked animated skin as its large image on every call.
func BuildLaunchingPresence(start int64, cfg *config.Config) *RPCData {
	rpc := &RPCData{
		LargeImage: GetLaunchingPlaceholderImageURL(),
		LargeText:  "LeagueRPC",
		SmallImage: leagueLogo(cfg),
		SmallText:  constants.SmallText,
		Details:    "Launching League...",
		State:      "LeagueRPC",
		Start:      start,
	}
	applyBadge(rpc, cfg.Display.Badge, cfg)
	return rpc
}

// isForcedClassicIconMode reports whether gameMode forces the classic icon
// as the small image regardless of rank.
func isForcedClassicIconMode(gameMode types.GameMode) bool {
	switch gameMode {
	case types.GameModeBrawl, "JADE", "KIWI_JADE":
		return true
	default:
		return false
	}
}

// getRankForQueue returns the appropriate rank emblem and text for the current queue
func getRankForQueue(st *state.State, queueID types.QueueID) (string, string) {
	switch queueID {
	case types.QueueSoloQ:
		if !st.SummonerRank.IsEmpty() {
			return GetRankEmblemURL(st.SummonerRank.Tier), st.SummonerRank.String()
		}

	case types.QueueFlex:
		if !st.SummonerRankFlex.IsEmpty() {
			return GetRankEmblemURL(st.SummonerRankFlex.Tier), st.SummonerRankFlex.String()
		}

	case types.QueueArena:
		if !st.ArenaRank.IsEmpty() {
			return GetArenaEmblemURL(st.ArenaRank.Tier), st.ArenaRank.String()
		}
	}

	// No rank for this queue or unranked
	return "", ""
}
