package config

import (
	"strings"
	"testing"
)

func TestLoad_V3TacticianSwitchBecomesTheMainImage(t *testing.T) {
	for shown, want := range map[string]string{"true": ImageTactician, "false": ImageTFTLogo} {
		writeConfigFile(t, `{"schema_version": 3, "discord_app_id": "999", "tft": {"enabled": true, "show_tactician": `+shown+`}}`)
		got, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got.TFT.MainImage.Source != want {
			t.Errorf("show_tactician %s: main image = %q, want %q", shown, got.TFT.MainImage.Source, want)
		}
		def := DefaultConfig()
		if got.TFT.Badge != def.TFT.Badge || got.Display.MainImage != def.Display.MainImage ||
			got.Display.Badge != def.Display.Badge || got.Display.LogoStyle != def.Display.LogoStyle {
			t.Errorf("new image settings are not at their defaults: %+v / %+v", got.Display, got.TFT)
		}
		if err := got.Validate(); err != nil {
			t.Errorf("upgraded config is invalid: %v", err)
		}
	}
}

func TestLoad_BrokenImageChoiceFallsBackAndKeepsTheLink(t *testing.T) {
	writeConfigFile(t, `{"schema_version": 4, "discord_app_id": "999",
		"display": {"main_image": {"source": "custom", "url": "http://old"}, "badge": {"source": "tactician"}}}`)
	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Display.MainImage != (ImageChoice{Source: ImageSummonerIcon, URL: "http://old"}) {
		t.Errorf("main image = %+v", got.Display.MainImage)
	}
	if got.Display.Badge.Source != ImageAuto {
		t.Errorf("badge = %+v", got.Display.Badge)
	}
}

func TestValidate_CustomImageNeedsAUsableLink(t *testing.T) {
	for link, ok := range map[string]bool{
		"https://example.com/cat.gif": true,
		"":                            false,
		"http://example.com/cat.gif":  false,
		"C:\\cat.gif":                 false,
		"https://example.com/" + strings.Repeat("a", 256): false,
	} {
		c := DefaultConfig()
		c.Display.Badge = ImageChoice{Source: ImageCustom, URL: link}
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("%q: Validate = %v, want ok=%v", link, err, ok)
		}
		// A link that isn't in use must never block saving.
		c.Display.Badge.Source = ImageHidden
		if err := c.Validate(); err != nil {
			t.Errorf("%q while hidden: %v", link, err)
		}
	}
}
