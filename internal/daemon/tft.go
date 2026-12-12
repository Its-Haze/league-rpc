package daemon

import (
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/discord"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/types"
)

// TFTSupervisor keeps the TFT connection up while the TFT client runs. It is
// an LCUSupervisor watching different processes.
type TFTSupervisor struct {
	*LCUSupervisor
}

// NewTFTSupervisor builds a TFTSupervisor. While enabled returns false the TFT
// client counts as not running, so nothing connects or stays connected.
func NewTFTSupervisor(
	connector Connector,
	checker ProcessChecker,
	enabled func() bool,
	retryInterval, connectPollInterval, processPollInterval time.Duration,
) *TFTSupervisor {
	gate := &processGate{}
	ls := NewLCUSupervisor(connector, &switchedChecker{checker: checker, enabled: enabled},
		retryInterval, connectPollInterval, processPollInterval, WithGate(gate))
	ls.processNames = tftProcessNames
	gate.detector = ls
	return &TFTSupervisor{LCUSupervisor: ls}
}

// switchedChecker reports nothing running while enabled returns false.
type switchedChecker struct {
	checker ProcessChecker
	enabled func() bool
}

func (c *switchedChecker) IsRunning(names ...string) (bool, error) {
	if !c.enabled() {
		return false, nil
	}
	return c.checker.IsRunning(names...)
}

// processGate holds connect attempts until the client is running. The Riot
// Client answers without TFT, so a successful connect proves nothing.
type processGate struct {
	detector LeagueDetector
}

func (g *processGate) Ready() (bool, error) { return g.detector.LeagueProcessDetected(), nil }

// anyDetector reports a game running when any of its detectors does.
type anyDetector []LeagueDetector

func (a anyDetector) LeagueProcessDetected() bool {
	for _, d := range a {
		if d.LeagueProcessDetected() {
			return true
		}
	}
	return false
}

// feed is one game client presence can come from.
type feed struct {
	sup   lcuRunner
	state *state.Manager

	// since orders connects, so the client opened last wins a tie. 0 means not
	// connected.
	since int
}

// feedPicker decides which connected client presence shows.
type feedPicker struct {
	feeds    []*feed
	config   func() *config.Config
	connects int
}

// pick returns the connected feed in the highest-priority state, or nil.
func (p *feedPicker) pick() *feed {
	cfg := p.config()
	var best *feed
	bestPriority := 0
	for _, f := range p.feeds {
		if !f.sup.Connected() {
			f.since = 0
			continue
		}
		if f.since == 0 {
			p.connects++
			f.since = p.connects
		}
		priority := feedPriority(f.state.Get(), cfg)
		if best == nil || priority > bestPriority || (priority == bestPriority && f.since > best.since) {
			best, bestPriority = f, priority
		}
	}
	return best
}

// feedPriority ranks what a client is doing. A client that would show nothing
// ranks last, so hiding one idle client never hides the other.
func feedPriority(st *state.State, cfg *config.Config) int {
	if discord.ShouldClearPresence(st, cfg) {
		return 0
	}
	switch st.GameFlowPhase {
	case types.GameFlowInProgress, types.GameFlowWatching, types.GameFlowReconnect:
		return 4
	case types.GameFlowMatchmaking, types.GameFlowReadyCheck, types.GameFlowCheckedIntoTournament,
		types.GameFlowChampSelect, types.GameFlowGameStart:
		return 3
	case types.GameFlowLobby:
		return 2
	default:
		return 1
	}
}
