package discord

import (
	"testing"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/constants"
	"github.com/its-haze/league-rpc/pkg/types"
)

const ownImage = "https://example.com/cat.gif"

func leagueState(phase types.GameFlowPhase) *state.State {
	st := state.NewState()
	st.GameFlowPhase = phase
	st.SummonerIcon = 588
	st.GameMode, st.MapID = "CLASSIC", types.MapSummonersRift
	st.QueueID = types.QueueSoloQ
	st.ChampionID, st.ChampionName, st.SkinID = "Chogath", "Cho'Gath", 1
	return st
}

func TestLeagueMainImage_OnlyOutsideMatches(t *testing.T) {
	skin := GetChampionSkinURL("Chogath", 1)
	for phase, inMatch := range map[types.GameFlowPhase]bool{
		types.GameFlowNone: false, types.GameFlowLobby: false, types.GameFlowMatchmaking: false,
		types.GameFlowChampSelect: false, types.GameFlowInProgress: true, types.GameFlowWatching: true,
	} {
		for choice, want := range map[config.ImageChoice]string{
			{Source: config.ImageSummonerIcon}:                GetProfileIconURL(588),
			{Source: config.ImageSummonerIcon, URL: ownImage}: GetProfileIconURL(588),
			{Source: config.ImageLeagueLogo}:                  GetLeagueLogoURL(),
			{Source: config.ImageCustom, URL: ownImage}:       ownImage,
		} {
			cfg := config.DefaultConfig()
			cfg.Display.MainImage = choice
			if inMatch {
				want = skin
			}
			if got := MapStateToPresence(leagueState(phase), cfg).LargeImage; got != want {
				t.Errorf("%s with %+v: large image = %q, want %q", phase, choice, got, want)
			}
		}
	}
}

func TestBadge_EveryStateUnlessRankTakesIt(t *testing.T) {
	ranked := types.RankedStats{Tier: types.TierGold, Division: types.DivisionII}
	for _, phase := range []types.GameFlowPhase{types.GameFlowNone, types.GameFlowLobby, types.GameFlowMatchmaking,
		types.GameFlowChampSelect, types.GameFlowInProgress, types.GameFlowWatching} {
		cfg := config.DefaultConfig()
		cfg.Display.Badge = config.ImageChoice{Source: config.ImageCustom, URL: ownImage}
		st := leagueState(phase)
		if got := MapStateToPresence(st, cfg); got.SmallImage != ownImage || got.SmallText != constants.SmallText {
			t.Errorf("%s: badge = %q (%q)", phase, got.SmallImage, got.SmallText)
		}

		cfg.Display.Badge.Source = config.ImageHidden
		if got := MapStateToPresence(st, cfg); got.SmallImage != "" || got.SmallText != "" {
			t.Errorf("%s: hidden badge = %q (%q)", phase, got.SmallImage, got.SmallText)
		}

		st.SummonerRank = ranked
		showsRank := phase != types.GameFlowNone && phase != types.GameFlowWatching
		if got := MapStateToPresence(st, cfg); (got.SmallImage == GetRankEmblemURL(types.TierGold)) != showsRank {
			t.Errorf("%s: ranked badge = %q, want the emblem: %v", phase, got.SmallImage, showsRank)
		}
	}
	cfg := config.DefaultConfig()
	cfg.Display.Badge.Source = config.ImageHidden
	if got := BuildLaunchingPresence(0, cfg); got.SmallImage != "" {
		t.Errorf("launching badge = %q, want it hidden", got.SmallImage)
	}
}

func TestLogoStyle_ChangesTheLeagueLogo(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Display.LogoStyle = config.LogoModern
	if got := MapStateToPresence(leagueState(types.GameFlowNone), cfg).SmallImage; got != GetLeagueLogoLargeURL() {
		t.Errorf("badge = %q, want the modern logo", got)
	}
}

func TestTFTMainImage(t *testing.T) {
	logo := GetMapIconURL(types.MapTFT)
	tests := []struct {
		choice       config.ImageChoice
		lobby, match string
		lobbyBadge   string
	}{
		{config.ImageChoice{Source: config.ImageTactician}, tacticianIcon, tacticianIcon, logo},
		{config.ImageChoice{Source: config.ImageTFTLogo}, logo, logo, GetLeagueLogoURL()},
		{config.ImageChoice{Source: config.ImageCustom, URL: ownImage}, ownImage, tacticianIcon, logo},
	}
	for _, tt := range tests {
		cfg := config.DefaultConfig()
		cfg.TFT.MainImage, cfg.TFT.ShowRank = tt.choice, false
		lobby := MapStateToPresence(tftState(types.GameFlowLobby), cfg)
		match := MapStateToPresence(tftState(types.GameFlowInProgress), cfg)
		if lobby.LargeImage != tt.lobby || match.LargeImage != tt.match || lobby.SmallImage != tt.lobbyBadge {
			t.Errorf("%s: lobby %q, match %q, badge %q", tt.choice.Source, lobby.LargeImage, match.LargeImage, lobby.SmallImage)
		}
	}

	// Nothing to step aside for until a tactician is known.
	cfg := config.DefaultConfig()
	cfg.TFT.MainImage = config.ImageChoice{Source: config.ImageCustom, URL: ownImage}
	st := tftState(types.GameFlowInProgress)
	st.TFTCompanionIcon = ""
	if got := MapStateToPresence(st, cfg).LargeImage; got != ownImage {
		t.Errorf("match without a tactician = %q, want the custom image", got)
	}
}
