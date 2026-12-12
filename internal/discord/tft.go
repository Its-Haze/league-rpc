package discord

import (
	"fmt"
	"strconv"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/presence/template"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/constants"
	"github.com/its-haze/league-rpc/pkg/types"
)

const tftName = "Teamfight Tactics"

// isTFT reports whether the TFT settings apply to st. The League client keeps
// the last game mode while idle, so its idle screen never counts.
func isTFT(st *state.State) bool {
	return st.TFTClient || (st.GameMode == types.GameModeTFT && !st.GameFlowPhase.IsInClient())
}

// BuildTFTPresence builds RPC data for every Teamfight Tactics phase.
func BuildTFTPresence(st *state.State, cfg *config.Config) *RPCData {
	ctx, start := tftPhase(st)

	rpc := &RPCData{
		LargeImage: GetMapIconURL(types.MapTFT),
		LargeText:  tftName,
		SmallImage: leagueLogo(cfg),
		SmallText:  constants.SmallText,
		Start:      start,
	}

	tactician := ""
	choice := cfg.TFT.MainImage
	if choice.Source != config.ImageTFTLogo && st.TFTCompanionIcon != "" {
		tactician = st.TFTCompanionName
		rpc.LargeImage = st.TFTCompanionIcon
		rpc.LargeText = st.TFTCompanionName
		rpc.SmallImage = GetMapIconURL(types.MapTFT)
	}
	// A match shows the tactician, the way League shows the champion.
	if choice.Source == config.ImageCustom && (ctx != template.ContextTFTInGame || tactician == "") {
		rpc.LargeImage = choice.URL
		rpc.LargeText = tftName
		rpc.SmallImage = GetMapIconURL(types.MapTFT)
	}
	if cfg.TFT.ShowRank && ctx != template.ContextTFTInClient && tftRankApplies(st) {
		rpc.SmallImage = GetRankEmblemURL(st.TFTRank.Tier)
		rpc.SmallText = st.TFTRank.String()
	} else {
		applyBadge(rpc, cfg.TFT.Badge, cfg)
	}

	emoji := ""
	if cfg.TFT.ShowEmojis {
		emoji = availabilityEmoji(st.Availability)
	}
	queue := queueDisplayName(st)
	if queue == string(types.GameModeTFT) {
		queue = tftName
	}
	data := map[string]string{
		"emoji":        emoji,
		"availability": string(st.Availability),
		"queue":        queue,
		"players":      strconv.Itoa(st.Players),
		"max_players":  strconv.Itoa(st.MaxPlayers),
		"tactician":    tactician,
	}
	if st.Level > 0 {
		data["level"] = strconv.Itoa(st.Level)
	}
	if cfg.TFT.ShowStats {
		addTFTStats(data, st)
	}

	rpc.Details, rpc.State = renderPresenceText(cfg, ctx, data)
	return rpc
}

// tftPhase picks the template and the timer's start for st's phase.
func tftPhase(st *state.State) (template.Context, int64) {
	switch st.GameFlowPhase {
	case types.GameFlowInProgress:
		return template.ContextTFTInGame, startOrNow(st.GameStartTime)
	case types.GameFlowLobby:
		return template.ContextTFTLobby, st.ApplicationStartTime
	case types.GameFlowMatchmaking, types.GameFlowReadyCheck, types.GameFlowCheckedIntoTournament,
		types.GameFlowChampSelect, types.GameFlowGameStart:
		return template.ContextTFTQueue, startOrNow(st.QueueStartTime)
	default:
		return template.ContextTFTInClient, st.ApplicationStartTime
	}
}

// tftRankApplies is false for Hyper Roll and Double Up, which have their own
// ladders that neither client reports.
func tftRankApplies(st *state.State) bool {
	if st.QueueID == types.QueueTFTHyperRoll || isDoubleUp(st.QueueID) {
		return false
	}
	return !st.TFTRank.IsEmpty()
}

// isDoubleUp covers the ranked, normal, bot and custom Double Up queues.
func isDoubleUp(id types.QueueID) bool {
	switch id {
	case types.QueueTFTDoubleUp, 1140, 1141, 1150, 3020:
		return true
	}
	return false
}

// addTFTStats fills the in-game tokens. Everything stays empty until the first
// round ends, so the template collapses to plain "In Game".
func addTFTStats(data map[string]string, st *state.State) {
	if st.TFTPlacement == 0 {
		if st.Level > 0 {
			data["stats"] = fmt.Sprintf("lvl: %d", st.Level)
		}
		return
	}

	// Double Up is placed per pair, and only the individual order is known.
	if !isDoubleUp(st.QueueID) {
		data["placement"] = ordinal(st.TFTPlacement)
	}
	if st.TFTHealth <= 0 {
		data["stats"] = "Eliminated"
		if data["placement"] != "" {
			data["stats"] = "Finished " + data["placement"]
		}
		return
	}
	data["health"] = strconv.Itoa(st.TFTHealth)
	data["stats"] = data["health"] + " HP"
	if data["placement"] != "" {
		data["stats"] += " · " + data["placement"]
	}
}

func availabilityEmoji(a types.Availability) string {
	if a == types.AvailabilityAway {
		return "\U0001F534" // red circle
	}
	return "\U0001F7E2" // green circle
}

func startOrNow(start int64) int64 {
	if start == 0 {
		return time.Now().Unix()
	}
	return start
}

// ordinal covers the eight places a lobby has.
func ordinal(n int) string {
	switch n {
	case 1:
		return "1st"
	case 2:
		return "2nd"
	case 3:
		return "3rd"
	}
	return strconv.Itoa(n) + "th"
}
