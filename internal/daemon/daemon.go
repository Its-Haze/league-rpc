package daemon

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/discord"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/types"
	"github.com/rs/zerolog"
)

// runner is anything Daemon can start and supervise for the duration of a
// run. *Supervisor and *LCUSupervisor both satisfy this.
type runner interface {
	Run(ctx context.Context)
}

// discordRunner also reports whether Discord is connected, so Daemon can
// resend presence the moment it reconnects. *Supervisor satisfies this.
type discordRunner interface {
	runner
	Connected() bool
}

// lcuRunner also reports LCU connection and League-process state, the
// inputs Daemon needs to pick real presence, placeholder, or cleared.
type lcuRunner interface {
	runner
	Connected() bool
	LeagueProcessDetected() bool
}

// liveGamePoller polls Live Client Data for champion/skin/KDA/timer detail
type liveGamePoller interface {
	Run(ctx context.Context, gameMode types.GameMode)
	RunSpectating(ctx context.Context)
}

// presenceMode is what Daemon currently shows on Discord. See ADR-0002.
type presenceMode int

const (
	modeUnknown presenceMode = iota
	modeConnected
	modePlaceholder
	modeCleared
)

// Daemon owns the Discord, LCU and TFT Connection Supervisors and drives Discord
// presence off their state. Run is the single seam here. See ADR-0002.
type Daemon struct {
	discord  discordRunner
	lcu      lcuRunner
	updater  *discord.Updater
	state    *state.Manager
	liveGame liveGamePoller
	logger   zerolog.Logger

	// tft is the standalone TFT client, nil until AddTFT.
	tft    *feed
	config func() *config.Config

	presencePollInterval time.Duration
	placeholderInterval  time.Duration

	// paused is a runtime flag, never persisted to Config. It starts false
	// on every Daemon and clears presence for as long as it is set.
	paused      atomic.Bool
	pauseSignal chan struct{}

	// lcuStalled is set once League has been running for lcuStallThreshold
	// without the LCU answering. Read by the GUI status view.
	lcuStalled atomic.Bool

	// discordLinked reports the Riot account's Discord link. Set by Wire; nil
	// in tests that don't care.
	discordLinked func() bool

	// clock is overridden in tests to drive the stall threshold.
	clock func() time.Time
}

// lcuStallThreshold is how long League can run without the LCU answering
// before it is treated as stalled rather than still starting up.
const lcuStallThreshold = 45 * time.Second

// now reads the clock, defaulting to time.Now when unset.
func (d *Daemon) now() time.Time {
	if d.clock != nil {
		return d.clock()
	}
	return time.Now()
}

// LCUStalled reports whether League has been running past
// lcuStallThreshold without the League Client API answering.
func (d *Daemon) LCUStalled() bool { return d.lcuStalled.Load() }

// New builds a Daemon that drives presence from stateMgr through updater.
func New(
	discordSup discordRunner,
	lcuSup lcuRunner,
	updater *discord.Updater,
	stateMgr *state.Manager,
	liveGame liveGamePoller,
	logger zerolog.Logger,
	presencePollInterval, placeholderInterval time.Duration,
) *Daemon {
	return &Daemon{
		discord:              discordSup,
		lcu:                  lcuSup,
		updater:              updater,
		state:                stateMgr,
		liveGame:             liveGame,
		logger:               logger,
		presencePollInterval: presencePollInterval,
		placeholderInterval:  placeholderInterval,
		pauseSignal:          make(chan struct{}, 1),
		config:               config.DefaultConfig,
	}
}

// AddTFT adds the standalone TFT client as a second source of presence. Call
// it before Run. cfg supplies the live settings used to rank the two clients.
func (d *Daemon) AddTFT(sup lcuRunner, stateMgr *state.Manager, cfg func() *config.Config) {
	d.tft = &feed{sup: sup, state: stateMgr}
	d.config = cfg
}

// TFTConnected reports whether the TFT client is being read.
func (d *Daemon) TFTConnected() bool { return d.tft != nil && d.tft.sup.Connected() }

// TFTProcessDetected reports whether the TFT client is running and turned on
// in settings.
func (d *Daemon) TFTProcessDetected() bool { return d.tft != nil && d.tft.sup.LeagueProcessDetected() }

// SetPaused sets the runtime pause flag and wakes the presence loop so it
// takes effect at once. Paused clears presence; unpausing resumes it.
func (d *Daemon) SetPaused(paused bool) {
	d.paused.Store(paused)
	select {
	case d.pauseSignal <- struct{}{}:
	default:
	}
}

// IsPaused reports the pause flag. A fresh Daemon is always unpaused.
func (d *Daemon) IsPaused() bool { return d.paused.Load() }

// DiscordConnected reports whether Discord IPC is currently reachable.
func (d *Daemon) DiscordConnected() bool { return d.discord.Connected() }

// LCUConnected reports whether the League Client API is currently reachable.
func (d *Daemon) LCUConnected() bool { return d.lcu.Connected() }

// LeagueProcessDetected reports whether League's own process is running.
func (d *Daemon) LeagueProcessDetected() bool { return d.lcu.LeagueProcessDetected() }

// DiscordLinked reports whether the Riot account is linked to Discord, which
// makes Riot publish a presence that competes with ours.
func (d *Daemon) DiscordLinked() bool { return d.discordLinked != nil && d.discordLinked() }

// LastSent returns the presence the Updater last pushed to Discord.
func (d *Daemon) LastSent() discord.LastSent { return d.updater.LastSent() }

// SubscribeState returns a fresh channel of state changes for the status
// bridge, independent of the presence loop's own subscription.
func (d *Daemon) SubscribeState() <-chan *state.State { return d.state.Subscribe() }

// Run starts every supervisor and the presence loop, and blocks until ctx
// is canceled; a connection failure on either side never returns early.
func (d *Daemon) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		d.discord.Run(ctx)
	}()
	go func() {
		defer wg.Done()
		d.lcu.Run(ctx)
	}()
	go func() {
		defer wg.Done()
		d.updater.Run(ctx)
	}()
	go func() {
		defer wg.Done()
		d.presenceLoop(ctx)
	}()

	if d.tft != nil {
		wg.Go(func() { d.tft.sup.Run(ctx) })
	}

	wg.Wait()
}

// presenceLoop shows the busiest connected client, a rotating placeholder
// while League is launching, or clears presence. See ADR-0002 and ADR-0007.
func (d *Daemon) presenceLoop(ctx context.Context) {
	ticker := time.NewTicker(d.presencePollInterval)
	defer ticker.Stop()

	cfgUpdates := d.updater.ConfigChanges()

	league := &feed{sup: d.lcu, state: d.state}
	picker := &feedPicker{feeds: []*feed{league}, config: d.config}
	var tftUpdates <-chan *state.State
	if d.tft != nil {
		picker.feeds = append(picker.feeds, d.tft)
		tftUpdates = d.tft.state.Updates()
	}

	// active is the client shown while mode == modeConnected.
	var active *feed

	mode := modeUnknown
	discordConnected := false
	waitingForDiscordLogged := false

	// stalledSince marks when League came up without an LCU connection.
	var stalledSince time.Time
	stallLogged := false

	var placeholderTicker *time.Ticker
	var placeholderC <-chan time.Time
	var placeholderStart int64

	stopPlaceholder := func() {
		if placeholderTicker != nil {
			placeholderTicker.Stop()
			placeholderTicker = nil
			placeholderC = nil
		}
	}
	defer stopPlaceholder()

	sendPlaceholder := func() {
		// Skip while Discord isn't connected yet; the reconnect handler below resends once it is.
		if !d.discord.Connected() {
			return
		}
		d.updater.UpdatePlaceholder(discord.BuildLaunchingPresence(placeholderStart, d.config()))
	}

	// The live game poller runs in one of two modes while mode == modeConnected:
	// "playing" during GameFlowInProgress, "spectating" during GameFlowWatching.
	const (
		liveNone = iota
		livePlaying
		liveSpectating
	)
	var liveGameCancel context.CancelFunc
	liveGameKind := liveNone

	var stopLiveGame func()
	stopLiveGame = func() {
		if liveGameKind == liveNone {
			return
		}
		liveGameKind = liveNone
		liveGameCancel()
		liveGameCancel = nil
	}
	startPlaying := func(gameMode types.GameMode) {
		if liveGameKind == livePlaying {
			return
		}
		stopLiveGame()
		liveGameKind = livePlaying
		var gameCtx context.Context
		gameCtx, liveGameCancel = context.WithCancel(ctx)
		go d.liveGame.Run(gameCtx, gameMode)
	}
	startSpectating := func() {
		if liveGameKind == liveSpectating {
			return
		}
		stopLiveGame()
		liveGameKind = liveSpectating
		var gameCtx context.Context
		gameCtx, liveGameCancel = context.WithCancel(ctx)
		go d.liveGame.RunSpectating(gameCtx)
	}
	defer stopLiveGame()

	// checkStall tracks how long League has been up without the LCU answering,
	// which in practice means credential discovery is failing.
	checkStall := func() {
		if !d.lcu.LeagueProcessDetected() || d.lcu.Connected() {
			stalledSince, stallLogged = time.Time{}, false
			d.lcuStalled.Store(false)
			return
		}
		if stalledSince.IsZero() {
			stalledSince = d.now()
		}
		waited := d.now().Sub(stalledSince)
		if waited < lcuStallThreshold {
			return
		}
		d.lcuStalled.Store(true)
		if !stallLogged {
			d.logger.Warn().
				Dur("waited", waited).
				Msg("League is running but the League Client API is not answering; check that League RPC can read the client's port")
			stallLogged = true
		}
	}

	// reconcile picks the presence mode from the current connection and pause
	// state. It runs on every poll tick and on any pause-flag change.
	reconcile := func() {
		// Pause is a runtime flag: while set, hold presence cleared the same
		// way League-not-running does, and skip the rest of the decision.
		if d.paused.Load() {
			stopPlaceholder()
			stopLiveGame()
			if mode != modeCleared {
				d.updater.ClearPresence()
				mode = modeCleared
			}
			return
		}

		// Discord can connect after the LCU already has; resend the
		// current mode's presence instead of waiting for a state change.
		nowConnected := d.discord.Connected()
		if nowConnected && !discordConnected {
			switch mode {
			case modeConnected:
				d.updater.ImmediateUpdate(active.state.Get())
			case modePlaceholder:
				sendPlaceholder()
			}
		}
		discordConnected = nowConnected

		// A game is up but Discord isn't reachable yet: log it once per
		// edge, not on every poll tick, so it isn't spammy.
		if (d.lcu.LeagueProcessDetected() || d.TFTProcessDetected()) && !nowConnected {
			if !waitingForDiscordLogged {
				d.logger.Info().Msg("A game client is running, waiting for Discord to be reachable")
				waitingForDiscordLogged = true
			}
		} else {
			waitingForDiscordLogged = false
		}

		checkStall()

		// Port 2999 only serves League matches, so the poller follows League
		// even while TFT is the one shown.
		if d.lcu.Connected() {
			st := d.state.Get()
			switch st.GameFlowPhase {
			case types.GameFlowInProgress:
				startPlaying(st.GameMode)
			case types.GameFlowWatching:
				startSpectating()
			default:
				stopLiveGame()
			}
		} else {
			stopLiveGame()
		}

		next := picker.pick()
		switch {
		case next != nil:
			if mode != modeConnected || next != active {
				stopPlaceholder()
				active = next
				mode = modeConnected
				// Skip while Discord isn't connected yet; the reconnect handler above resends once it is.
				if d.discord.Connected() {
					d.updater.ImmediateUpdate(active.state.Get())
				}
			}

		case d.lcu.LeagueProcessDetected():
			if mode != modePlaceholder {
				mode = modePlaceholder
				placeholderStart = time.Now().Unix()
				sendPlaceholder()
				placeholderTicker = time.NewTicker(d.placeholderInterval)
				placeholderC = placeholderTicker.C
			}

		default:
			if mode != modeCleared {
				stopPlaceholder()
				d.updater.ClearPresence()
				mode = modeCleared
			}
		}
	}

	// onState handles a change in one client: it either updates what is shown
	// or may hand the presence to the other client.
	onState := func(from *feed, st *state.State) {
		if mode != modeConnected {
			return
		}
		if picker.pick() != active {
			reconcile()
		} else if from == active {
			d.updater.DelayUpdate(st)
		}
	}

	for {
		select {
		case <-ctx.Done():
			return

		case st, ok := <-d.state.Updates():
			if !ok {
				return
			}
			onState(league, st)

		case st, ok := <-tftUpdates:
			if !ok {
				return
			}
			onState(d.tft, st)

		case <-cfgUpdates:
			// Display settings may have changed; reflect them now instead of
			// waiting for the next real state change or poll tick.
			if mode == modeConnected {
				if next := picker.pick(); next != nil {
					active = next
				}
				d.updater.ImmediateUpdate(active.state.Get())
			}

		case <-placeholderC:
			sendPlaceholder()

		case <-d.pauseSignal:
			reconcile()

		case <-ticker.C:
			reconcile()
		}
	}
}
