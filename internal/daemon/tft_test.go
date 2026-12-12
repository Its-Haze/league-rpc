package daemon

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/discord"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/types"
	"github.com/rs/zerolog"
)

// twoClients is a running Daemon with a controllable League and TFT client.
type twoClients struct {
	league, tft           *fakeLCURunner
	leagueState, tftState *state.Manager
	sender                *fakePresenceSender
	poller                *fakeLiveGamePoller
	store                 *config.Store
}

func startTwoClients(t *testing.T, edits ...func(*config.Config)) *twoClients {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Advanced.UpdateInterval = 1
	for _, edit := range edits {
		edit(cfg)
	}
	sender := &fakePresenceSender{}
	sender.connected.Store(true)
	c := &twoClients{
		league: &fakeLCURunner{}, tft: &fakeLCURunner{},
		leagueState: state.NewManager(zerolog.Nop()), tftState: state.NewManager(zerolog.Nop()),
		sender: sender, poller: &fakeLiveGamePoller{}, store: config.NewStore(cfg),
	}
	discordRunner := &fakeRunner{}
	discordRunner.connected.Store(true)
	c.setTFT(types.GameFlowNone)

	d := New(discordRunner, c.league, discord.NewUpdater(sender, c.store, zerolog.Nop()), c.leagueState, c.poller,
		zerolog.Nop(), testPollInterval, testPollInterval)
	d.AddTFT(c.tft, c.tftState, c.store.Load)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go d.Run(ctx)
	return c
}

func (c *twoClients) setTFT(phase types.GameFlowPhase) {
	c.tftState.UpdateField(func(s *state.State) {
		s.TFTClient = true
		s.GameMode = types.GameModeTFT
		s.QueueName = "Teamfight Tactics (Ranked)"
		s.GameFlowPhase = phase
	})
}

func (c *twoClients) setLeague(phase types.GameFlowPhase) {
	c.leagueState.UpdateField(func(s *state.State) {
		s.QueueName = "Ranked Solo/Duo"
		s.GameFlowPhase = phase
	})
}

func (c *twoClients) waitForState(t *testing.T, want string) {
	t.Helper()
	waitFor(t, testTimeout, func() bool {
		last := c.sender.lastSend()
		return last != nil && last.State == want
	})
}

func TestTwoClients_TFTOnly(t *testing.T) {
	c := startTwoClients(t)
	c.tft.connected.Store(true)
	c.waitForState(t, "In Teamfight Tactics")
	c.setTFT(types.GameFlowMatchmaking)
	c.waitForState(t, "In Queue")

	cleared := c.sender.clearCount()
	c.tft.connected.Store(false)
	waitFor(t, testTimeout, func() bool { return c.sender.clearCount() > cleared })
}

func TestTwoClients_LeagueQueueAndGameBeatIdleTFT(t *testing.T) {
	c := startTwoClients(t)
	c.league.connected.Store(true)
	c.waitForState(t, "In Client")
	c.tft.connected.Store(true)
	c.waitForState(t, "In Teamfight Tactics") // opened last, both idle

	c.setLeague(types.GameFlowMatchmaking)
	c.waitForState(t, "In Queue")
	if got := c.sender.lastSend().Details; got != "Ranked Solo/Duo" {
		t.Errorf("Details = %q, want the League queue", got)
	}
	c.setLeague(types.GameFlowWatching)
	c.waitForState(t, "Spectating")

	// TFT changing in the background must not take over.
	c.setTFT(types.GameFlowLobby)
	time.Sleep(5 * testPollInterval)
	c.waitForState(t, "Spectating")

	c.setLeague(types.GameFlowNone)
	c.waitForState(t, "In Lobby (0/0)")
}

func TestTwoClients_TFTMatchBeatsLeagueQueue(t *testing.T) {
	c := startTwoClients(t)
	c.league.connected.Store(true)
	c.tft.connected.Store(true)
	c.setLeague(types.GameFlowMatchmaking)
	c.waitForState(t, "In Queue")
	c.setTFT(types.GameFlowInProgress)
	c.waitForState(t, "In Game")

	if c.poller.startCount() != 0 {
		t.Error("the League live game poller ran for a TFT match")
	}
}

func TestTwoClients_HiddenIdleTFTDoesNotHideLeague(t *testing.T) {
	c := startTwoClients(t, func(cfg *config.Config) { cfg.TFT.ShowInClient = false })
	c.league.connected.Store(true)
	c.waitForState(t, "In Client")
	c.tft.connected.Store(true)
	time.Sleep(5 * testPollInterval)
	c.waitForState(t, "In Client")
}

func TestTwoClients_NoLaunchingPlaceholderWhileTFTShows(t *testing.T) {
	c := startTwoClients(t)
	c.tft.connected.Store(true)
	c.waitForState(t, "In Teamfight Tactics")
	sends := c.sender.sendCount()
	c.league.leagueDetected.Store(true)
	time.Sleep(5 * testPollInterval)
	if c.sender.sendCount() != sends {
		t.Errorf("sent %q while League was starting", c.sender.lastSend().Details)
	}
}

func TestTFTSupervisor_ConnectsOnlyForAnEnabledRunningClient(t *testing.T) {
	connector := &fakeConnector{}
	checker := &fakeProcessChecker{}
	var enabled atomic.Bool
	sup := NewTFTSupervisor(connector, checker, enabled.Load, testRetryInterval, testPollInterval, testPollInterval)
	go sup.Run(t.Context())

	time.Sleep(5 * testRetryInterval)
	if sup.Connected() {
		t.Fatal("connected with no TFT client running")
	}

	checker.running = true
	time.Sleep(5 * testRetryInterval)
	if sup.Connected() {
		t.Fatal("connected while TFT is turned off")
	}

	enabled.Store(true)
	waitFor(t, testTimeout, sup.Connected)
	enabled.Store(false)
	waitFor(t, testTimeout, func() bool { return !sup.Connected() })
}

func TestAnyDetector_DiscordGateAcceptsEitherGame(t *testing.T) {
	league, tft := &fakeLeagueDetector{}, &fakeLeagueDetector{}
	either := anyDetector{league, tft}
	if either.LeagueProcessDetected() {
		t.Error("detected a game with neither running")
	}
	tft.detected.Store(true)
	if !either.LeagueProcessDetected() {
		t.Error("TFT alone did not open the gate")
	}
}
