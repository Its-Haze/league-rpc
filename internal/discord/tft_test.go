package discord

import (
	"testing"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/constants"
	"github.com/its-haze/league-rpc/pkg/types"
)

const tacticianIcon = "https://example.test/ossia.png"

// tftState is the standalone client's state in a ranked match.
func tftState(phase types.GameFlowPhase) *state.State {
	st := state.NewState()
	st.TFTClient = true
	st.GameMode = types.GameModeTFT
	st.MapID = types.MapTFT
	st.GameFlowPhase = phase
	st.QueueID = 1100
	st.QueueName = "Teamfight Tactics (Ranked)"
	st.Players, st.MaxPlayers = 2, 3
	st.ApplicationStartTime = 500
	st.TFTCompanionName, st.TFTCompanionIcon = "Ossia", tacticianIcon
	st.TFTRank = types.RankedStats{Tier: types.TierSilver, Division: types.DivisionIII, PointsUnknown: true}
	return st
}

func TestTFTPresence_EveryPhase(t *testing.T) {
	const ranked = "Teamfight Tactics (Ranked)"
	tests := []struct {
		phase          types.GameFlowPhase
		details, state string
		start          int64
	}{
		{types.GameFlowNone, "\U0001F7E2  Online", "In Teamfight Tactics", 500},
		{types.GameFlowLobby, ranked, "In Lobby (2/3)", 500},
		{types.GameFlowMatchmaking, ranked, "In Queue", 700},
		{types.GameFlowInProgress, ranked, "In Game · 72 HP · 3rd", 900},
	}
	for _, tt := range tests {
		t.Run(string(tt.phase), func(t *testing.T) {
			st := tftState(tt.phase)
			st.QueueStartTime, st.GameStartTime = 700, 900
			st.TFTHealth, st.TFTPlacement = 72, 3

			got := MapStateToPresence(st, config.DefaultConfig())
			if got.Details != tt.details || got.State != tt.state || got.Start != tt.start {
				t.Errorf("got %q / %q / %d, want %q / %q / %d", got.Details, got.State, got.Start, tt.details, tt.state, tt.start)
			}
			if got.LargeImage != tacticianIcon || got.LargeText != "Ossia" {
				t.Errorf("large image = %q (%q), want the tactician", got.LargeImage, got.LargeText)
			}
		})
	}
}

func TestTFTPresence_Stats(t *testing.T) {
	tests := []struct {
		name              string
		queue             types.QueueID
		health, placement int
		want              string
	}{
		{"before the first round ends", 1100, 0, 0, "In Game"},
		{"alive", 1100, 34, 1, "In Game · 34 HP · 1st"},
		{"out of the match", 1100, -12, 5, "In Game · Finished 5th"},
		{"double up alive", types.QueueTFTDoubleUp, 40, 4, "In Game · 40 HP"},
		{"double up out", types.QueueTFTDoubleUp, 0, 7, "In Game · Eliminated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := tftState(types.GameFlowInProgress)
			st.QueueID, st.TFTHealth, st.TFTPlacement = tt.queue, tt.health, tt.placement
			if got := BuildTFTPresence(st, config.DefaultConfig()).State; got != tt.want {
				t.Errorf("State = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTFTPresence_TogglesAreSeparateFromLeague(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.TFT = config.TFTConfig{Enabled: true, ShowInClient: true, MainImage: config.ImageChoice{Source: config.ImageTFTLogo}}
	st := tftState(types.GameFlowInProgress)
	st.TFTHealth, st.TFTPlacement = 72, 3

	got := BuildTFTPresence(st, cfg)
	if got.State != "In Game" {
		t.Errorf("State = %q, want stats hidden", got.State)
	}
	if got.LargeImage != GetMapIconURL(types.MapTFT) || got.LargeText != "Teamfight Tactics" {
		t.Errorf("large image = %q, want the TFT icon", got.LargeImage)
	}
	if got.SmallImage != GetLeagueLogoURL() || got.SmallText != constants.SmallText {
		t.Errorf("small image = %q (%q), want no rank", got.SmallImage, got.SmallText)
	}

	st.GameFlowPhase = types.GameFlowNone
	if details := BuildTFTPresence(st, cfg).Details; details != "Online" {
		t.Errorf("Details = %q, want no emoji", details)
	}
}

func TestTFTPresence_Rank(t *testing.T) {
	tests := []struct {
		name  string
		phase types.GameFlowPhase
		queue types.QueueID
		shown bool
	}{
		{"ranked lobby", types.GameFlowLobby, 1100, true},
		{"ranked match", types.GameFlowInProgress, 1100, true},
		{"double up has its own ladder", types.GameFlowInProgress, types.QueueTFTDoubleUp, false},
		{"hyper roll has its own ladder", types.GameFlowMatchmaking, types.QueueTFTHyperRoll, false},
		{"idle", types.GameFlowNone, 1100, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := tftState(tt.phase)
			st.QueueID = tt.queue
			got := BuildTFTPresence(st, config.DefaultConfig())
			if shown := got.SmallText == "Silver III"; shown != tt.shown {
				t.Errorf("SmallText = %q, rank shown = %v, want %v", got.SmallText, shown, tt.shown)
			}
		})
	}
}

func TestTFTPresence_UnknownStartFallsBackToNow(t *testing.T) {
	before := time.Now().Unix()
	if got := BuildTFTPresence(tftState(types.GameFlowInProgress), config.DefaultConfig()); got.Start < before {
		t.Errorf("Start = %d, want now", got.Start)
	}
}

// The League client keeps the last game mode while idle, so a past TFT game
// there must not turn its idle screen into TFT.
func TestMapStateToPresence_LeagueIdleAfterTFTStaysLeague(t *testing.T) {
	st := state.NewState()
	st.GameMode = types.GameModeTFT
	if got := MapStateToPresence(st, config.DefaultConfig()); got.State != "In Client" {
		t.Errorf("State = %q, want In Client", got.State)
	}
}

func TestMapStateToPresence_TFTThroughTheLeagueClientKeepsLevel(t *testing.T) {
	st := state.NewState()
	st.GameMode = types.GameModeTFT
	st.GameFlowPhase = types.GameFlowInProgress
	st.Level = 7
	if got := MapStateToPresence(st, config.DefaultConfig()); got.State != "In Game · lvl: 7" || got.LargeImage == "" {
		t.Errorf("got %q with image %q", got.State, got.LargeImage)
	}
}

func TestShouldClearPresence_EachClientHasItsOwnToggle(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Presence.ShowInClient = false
	if ShouldClearPresence(tftState(types.GameFlowNone), cfg) {
		t.Error("League's toggle hid the TFT client")
	}
	cfg.TFT.ShowInClient = false
	if !ShouldClearPresence(tftState(types.GameFlowNone), cfg) {
		t.Error("TFT idle presence was not cleared")
	}
	if ShouldClearPresence(tftState(types.GameFlowLobby), cfg) {
		t.Error("a lobby is not idle")
	}
}
