package config

import (
	"fmt"
	"net/url"
	"slices"
)

// Where a presence image comes from. Each setting accepts its own subset.
const (
	ImageAuto         = "auto"          // whatever fits what the player is doing
	ImageSummonerIcon = "summoner_icon" // the player's own icon
	ImageTactician    = "tactician"     // the equipped TFT tactician
	ImageLeagueLogo   = "league_logo"
	ImageTFTLogo      = "tft_logo"
	ImageCustom       = "custom" // the choice's URL
	ImageHidden       = "hidden"
)

// League logo styles.
const (
	LogoClassic = "classic"
	LogoModern  = "modern"
)

// MaxImageURLLength keeps a custom link within what Discord accepts. A longer
// one gets the whole presence rejected, not only the image.
const MaxImageURLLength = 256

// ImageChoice is one image setting. URL is kept while another source is
// selected, so going back to a custom image doesn't mean pasting it again.
type ImageChoice struct {
	Source string `json:"source"`
	URL    string `json:"url"`
}

// The sources each setting accepts, its default first.
var (
	leagueMainSources = []string{ImageSummonerIcon, ImageLeagueLogo, ImageCustom}
	tftMainSources    = []string{ImageTactician, ImageTFTLogo, ImageCustom}
	badgeSources      = []string{ImageAuto, ImageLeagueLogo, ImageCustom, ImageHidden}
)

type imageSetting struct {
	name    string
	choice  *ImageChoice
	sources []string
}

func (c *Config) imageSettings() []imageSetting {
	return []imageSetting{
		{"display.main_image", &c.Display.MainImage, leagueMainSources},
		{"display.badge", &c.Display.Badge, badgeSources},
		{"tft.main_image", &c.TFT.MainImage, tftMainSources},
		{"tft.badge", &c.TFT.Badge, badgeSources},
	}
}

func (s imageSetting) validate() error {
	if !slices.Contains(s.sources, s.choice.Source) {
		return fmt.Errorf("%s: unknown source %q", s.name, s.choice.Source)
	}
	if s.choice.Source == ImageCustom {
		if err := ValidateImageURL(s.choice.URL); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
	}
	return nil
}

// ValidateImageURL checks the shape of a custom image link. The message is
// meant for the user.
func ValidateImageURL(raw string) error {
	if len(raw) > MaxImageURLLength {
		return fmt.Errorf("that link is too long for Discord, which takes up to %d characters", MaxImageURLLength)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("enter a full link that starts with https://")
	}
	return nil
}
