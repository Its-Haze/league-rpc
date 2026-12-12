package discord

import (
	"github.com/its-haze/league-rpc/internal/config"
	"github.com/its-haze/league-rpc/internal/state"
	"github.com/its-haze/league-rpc/pkg/constants"
)

// leagueLogo returns the League logo in the style the user picked.
func leagueLogo(cfg *config.Config) string {
	if cfg.Display.LogoStyle == config.LogoModern {
		return GetLeagueLogoLargeURL()
	}
	return GetLeagueLogoURL()
}

// leagueMainImage is the large image for every League state before a match.
func leagueMainImage(st *state.State, cfg *config.Config) string {
	switch cfg.Display.MainImage.Source {
	case config.ImageLeagueLogo:
		return leagueLogo(cfg)
	case config.ImageCustom:
		return cfg.Display.MainImage.URL
	default:
		return GetProfileIconURL(st.SummonerIcon)
	}
}

// applyBadge replaces the small image a builder picked with the user's choice.
// Builders skip it while that image is a rank emblem, which has its own setting.
func applyBadge(rpc *RPCData, choice config.ImageChoice, cfg *config.Config) {
	switch choice.Source {
	case config.ImageLeagueLogo:
		rpc.SmallImage, rpc.SmallText = leagueLogo(cfg), constants.SmallText
	case config.ImageCustom:
		rpc.SmallImage, rpc.SmallText = choice.URL, constants.SmallText
	case config.ImageHidden:
		rpc.SmallImage, rpc.SmallText = "", ""
	}
}
