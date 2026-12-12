package app

import (
	"github.com/its-haze/league-rpc/internal/discord"
	"github.com/its-haze/league-rpc/internal/presence/template"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/types"
)

// Giftwrapped Poro (Snowdown 2013), the sample summoner icon.
const previewProfileIconID = 588

// Ossia, the default starter Little Legend, the sample tactician.
const previewTFTCompanionIconPath = "loot/companions/akalidragon/loot_akalidragon_ossia_tier1.png"

var previewPhases = map[template.Context]types.GameFlowPhase{
	template.ContextInClient:    types.GameFlowNone,
	template.ContextLobby:       types.GameFlowLobby,
	template.ContextCustomLobby: types.GameFlowLobby,
	template.ContextQueue:       types.GameFlowMatchmaking,
	template.ContextChampSelect: types.GameFlowChampSelect,
	template.ContextInGame:      types.GameFlowInProgress,
	template.ContextSpectating:  types.GameFlowWatching,
	template.ContextTFTInClient: types.GameFlowNone,
	template.ContextTFTLobby:    types.GameFlowLobby,
	template.ContextTFTQueue:    types.GameFlowMatchmaking,
	template.ContextTFTInGame:   types.GameFlowInProgress,
}

// previewState is a sample player doing what ctx describes.
func previewState(ctx template.Context) *state.State {
	st := state.NewState()
	st.GameFlowPhase = previewPhases[ctx]
	st.SummonerIcon = previewProfileIconID

	switch ctx {
	case template.ContextTFTInClient, template.ContextTFTLobby, template.ContextTFTQueue, template.ContextTFTInGame:
		st.TFTClient = true
		st.GameMode, st.MapID = types.GameModeTFT, types.MapTFT
		st.TFTCompanionName = "Ossia"
		st.TFTCompanionIcon = discord.GetTFTCompanionURL(previewTFTCompanionIconPath)
		st.TFTRank = types.RankedStats{Tier: types.TierGold, Division: types.DivisionII}
		return st
	}

	st.GameMode, st.MapID = "CLASSIC", types.MapSummonersRift
	st.QueueID = types.QueueSoloQ
	st.SummonerRank = types.RankedStats{Tier: types.TierGold, Division: types.DivisionII}
	st.ChampionID, st.ChampionName, st.SkinID = "Chogath", "Cho'Gath", 1
	st.IsCustom = ctx == template.ContextCustomLobby
	return st
}
