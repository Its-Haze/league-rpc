package daemon

import (
	"net/http"

	"github.com/its-haze/league-rpc/internal/championdata"
	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/discord"
	"github.com/its-haze/league-rpc/internal/lcu"
	"github.com/its-haze/league-rpc/internal/livegame"
	"github.com/its-haze/league-rpc/internal/process"
	"github.com/its-haze/league-rpc/internal/riotclient"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/internal/tft"
	"github.com/rs/zerolog"
)

// Wire builds a fully connected Daemon from a config Store and logger. The
// GUI app and the headless launcher both call this so they run the same graph.
func Wire(store *config.Store, logger zerolog.Logger) *Daemon {
	stateMgr := state.NewManager(logger)
	discordClient := discord.NewClient(store, logger)
	liveGameClient := livegame.NewClient(livegame.NewProductionHTTPDoer())
	lcuClient := lcu.NewClient(stateMgr, store, logger, liveGameClient)
	updater := discord.NewUpdater(discordClient, store, logger)
	checker := process.NewChecker()

	lcuSup := NewLeagueSupervisor(lcuClient, checker)

	tftState := state.NewManager(logger)
	tftSource := tft.NewSource(
		riotclient.New(riotclient.Options{Logger: logger}),
		tft.NewCatalogue(&http.Client{}),
		tft.NewMatchFile(),
		tftState,
		logger,
	)
	tftSup := NewProductionTFTSupervisor(tftSource, checker, func() bool { return store.Load().TFT.Enabled })

	discordSup := NewDiscordSupervisor(discordClient, checker, anyDetector{lcuSup, tftSup})

	championResolver := championdata.NewResolver(championdata.NewProductionHTTPDoer())
	liveGamePoller := livegame.NewPoller(liveGameClient, championResolver, stateMgr, store, logger)

	d := New(discordSup, lcuSup, updater, stateMgr, liveGamePoller, logger,
		DefaultPresencePollInterval, DefaultPlaceholderInterval)
	d.AddTFT(tftSup, tftState, store.Load)
	d.discordLinked = func() bool {
		return lcuClient.DiscordLinked() || tftSource.DiscordLinked()
	}
	return d
}
