package config

import (
	"errors"
	"fmt"

	"github.com/its-haze/league-rpc/internal/presence/template"
	"github.com/its-haze/league-rpc/pkg/constants"
)

// CurrentSchemaVersion is the version stamped on every config the app writes.
const CurrentSchemaVersion = 4

// Config is the versioned settings tree. It is persisted as JSON and edited
// through the GUI; nothing reads settings from CLI flags.
type Config struct {
	SchemaVersion      int    `json:"schema_version"`
	DiscordAppID       string `json:"discord_app_id"`
	Theme              string `json:"theme"`               // system | light | dark
	OnboardingComplete bool   `json:"onboarding_complete"` // first-run walkthrough finished

	Display  DisplayConfig  `json:"display"`
	Presence PresenceConfig `json:"presence"`
	TFT      TFTConfig      `json:"tft"`
	Behavior BehaviorConfig `json:"behavior"`
	Advanced AdvancedConfig `json:"advanced"`
}

// DisplayConfig holds what presence shows.
type DisplayConfig struct {
	Default   DisplayDefaults `json:"default"`
	MainImage ImageChoice     `json:"main_image"` // outside matches; a match shows the champion
	Badge     ImageChoice     `json:"badge"`      // the corner image, unless a rank emblem takes it
	LogoStyle string          `json:"logo_style"` // classic | modern
}

// DisplayDefaults is the global on/off state for the two display toggles.
type DisplayDefaults struct {
	ShowRank  bool `json:"show_rank"`  // rank emblem and LP
	ShowStats bool `json:"show_stats"` // KDA and creep score
}

// PresenceConfig holds presence-wide text settings.
type PresenceConfig struct {
	ShowEmojis   bool                    `json:"show_emojis"`    // online/away emoji
	ShowInClient bool                    `json:"show_in_client"` // presence while idle in client
	Templates    map[string]TemplatePair `json:"templates"`      // per-context text, keyed by context
}

// TFTConfig holds what presence shows for Teamfight Tactics, separately from
// League. Its text lives in Presence.Templates under the tft-* contexts.
type TFTConfig struct {
	Enabled      bool `json:"enabled"`        // show the TFT client on Discord at all
	ShowRank     bool `json:"show_rank"`      // rank emblem
	ShowStats    bool `json:"show_stats"`     // health and placement
	ShowEmojis   bool `json:"show_emojis"`    // online/away emoji
	ShowInClient bool `json:"show_in_client"` // presence while idle in the TFT client

	// DiscordAppID is the application TFT shows under. Empty means League's.
	DiscordAppID string `json:"discord_app_id"`

	MainImage ImageChoice `json:"main_image"` // a custom one gives way to the tactician in a match
	Badge     ImageChoice `json:"badge"`      // the corner image, unless a rank emblem takes it
}

// TFTAppID returns the Discord application Teamfight Tactics shows under.
func (c *Config) TFTAppID() string {
	if c.TFT.DiscordAppID == "" {
		return c.DiscordAppID
	}
	return c.TFT.DiscordAppID
}

// defaultTFTConfig turns everything on.
func defaultTFTConfig() TFTConfig {
	return TFTConfig{
		Enabled:      true,
		ShowRank:     true,
		ShowStats:    true,
		ShowEmojis:   true,
		ShowInClient: true,
		DiscordAppID: constants.DiscordAppIDTFT,
		MainImage:    ImageChoice{Source: ImageTactician},
		Badge:        ImageChoice{Source: ImageAuto},
	}
}

// TemplatePair is the editable text for one presence context: the two lines
// Discord renders.
type TemplatePair struct {
	Details string `json:"details"`
	State   string `json:"state"`
}

// BehaviorConfig holds launch-related settings.
type BehaviorConfig struct {
	LaunchAtStartup bool   `json:"launch_at_startup"` // start with Windows
	CloseAction     string `json:"close_action"`      // ask | tray | quit
	NotifyUpdates   bool   `json:"notify_updates"`    // show system notifications when update available
}

// AdvancedConfig holds tuning knobs and debug options.
type AdvancedConfig struct {
	UpdateInterval       int  `json:"update_interval"`        // RPC update throttle, ms
	StatsPollingInterval int  `json:"stats_polling_interval"` // in-game stats poll, ms
	DebugMode            bool `json:"debug_mode"`             // verbose logging
}

// DefaultConfig returns a fully populated tree at the current schema version.
func DefaultConfig() *Config {
	return &Config{
		SchemaVersion:      CurrentSchemaVersion,
		DiscordAppID:       constants.DiscordAppIDDefault,
		Theme:              ThemeSystem,
		OnboardingComplete: false,
		Display: DisplayConfig{
			Default:   DisplayDefaults{ShowRank: true, ShowStats: true},
			MainImage: ImageChoice{Source: ImageSummonerIcon},
			Badge:     ImageChoice{Source: ImageAuto},
			LogoStyle: LogoClassic,
		},
		Presence: PresenceConfig{
			ShowEmojis:   true,
			ShowInClient: true,
			Templates:    defaultTemplates(),
		},
		TFT: defaultTFTConfig(),
		Behavior: BehaviorConfig{
			LaunchAtStartup: true,
			CloseAction:     CloseAsk,
			NotifyUpdates:   true,
		},
		Advanced: AdvancedConfig{
			UpdateInterval:       1500,
			StatsPollingInterval: 3000,
			DebugMode:            false,
		},
	}
}

// defaultTemplates returns the built-in per-context presence templates.
func defaultTemplates() map[string]TemplatePair {
	m := make(map[string]TemplatePair, len(template.Contexts()))
	for _, ctx := range template.Contexts() {
		d, s := template.Default(ctx)
		m[string(ctx)] = TemplatePair{Details: d, State: s}
	}
	return m
}

// Bounds for the numeric settings. Shared by Validate and clamp so the
// reject path and the load-time repair path can't drift apart.
const (
	MinUpdateInterval       = 500
	MaxUpdateInterval       = 10000
	MinStatsPollingInterval = 1000
	MaxStatsPollingInterval = 30000
)

// Theme values.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

func validTheme(t string) bool {
	return t == ThemeSystem || t == ThemeLight || t == ThemeDark
}

// What closing the window does. CloseAsk shows the in-app confirmation; the
// other two skip it once the user has picked "remember my choice".
const (
	CloseAsk  = "ask"
	CloseTray = "tray"
	CloseQuit = "quit"
)

func validCloseAction(a string) bool {
	return a == CloseAsk || a == CloseTray || a == CloseQuit
}

// Validate reports every problem with c without changing it. Store.Apply and
// Save call this and surface the error; the GUI shows it next to the field.
func (c *Config) Validate() error {
	var errs []error

	if c.DiscordAppID == "" {
		errs = append(errs, errors.New("discord_app_id must not be empty"))
	}
	if !validTheme(c.Theme) {
		errs = append(errs, fmt.Errorf("theme must be one of %q, %q, %q", ThemeSystem, ThemeLight, ThemeDark))
	}
	for _, s := range c.imageSettings() {
		if err := s.validate(); err != nil {
			errs = append(errs, err)
		}
	}
	if c.Display.LogoStyle != LogoClassic && c.Display.LogoStyle != LogoModern {
		errs = append(errs, fmt.Errorf("logo_style must be one of %q, %q", LogoClassic, LogoModern))
	}
	if !validCloseAction(c.Behavior.CloseAction) {
		errs = append(errs, fmt.Errorf("close_action must be one of %q, %q, %q", CloseAsk, CloseTray, CloseQuit))
	}
	if c.Advanced.UpdateInterval < MinUpdateInterval || c.Advanced.UpdateInterval > MaxUpdateInterval {
		errs = append(errs, fmt.Errorf("update_interval must be between %d and %d ms", MinUpdateInterval, MaxUpdateInterval))
	}
	if c.Advanced.StatsPollingInterval < MinStatsPollingInterval || c.Advanced.StatsPollingInterval > MaxStatsPollingInterval {
		errs = append(errs, fmt.Errorf("stats_polling_interval must be between %d and %d ms", MinStatsPollingInterval, MaxStatsPollingInterval))
	}

	return errors.Join(errs...)
}

// clamp forces c into valid bounds in place. Only the load path uses it, so a
// hand-broken or older config file on disk still boots with sane values.
func (c *Config) clamp() {
	def := DefaultConfig()

	if c.DiscordAppID == "" {
		c.DiscordAppID = def.DiscordAppID
	}
	if !validTheme(c.Theme) {
		c.Theme = def.Theme
	}
	// A config written before these existed has them blank, so this also fills
	// in their defaults.
	for _, s := range c.imageSettings() {
		if s.validate() != nil {
			s.choice.Source = s.sources[0]
		}
	}
	if c.Display.LogoStyle != LogoModern {
		c.Display.LogoStyle = LogoClassic
	}
	// Also the upgrade path: a config written before this field existed has it
	// empty and lands on the default rather than failing to load.
	if !validCloseAction(c.Behavior.CloseAction) {
		c.Behavior.CloseAction = def.Behavior.CloseAction
	}
	if c.Advanced.UpdateInterval < MinUpdateInterval || c.Advanced.UpdateInterval > MaxUpdateInterval {
		c.Advanced.UpdateInterval = def.Advanced.UpdateInterval
	}
	if c.Advanced.StatsPollingInterval < MinStatsPollingInterval {
		c.Advanced.StatsPollingInterval = MinStatsPollingInterval
	}
	if c.Advanced.StatsPollingInterval > MaxStatsPollingInterval {
		c.Advanced.StatsPollingInterval = MaxStatsPollingInterval
	}
	if c.Presence.Templates == nil {
		c.Presence.Templates = map[string]TemplatePair{}
	}
	// Backfill any context the file is missing so the GUI always has an entry
	// to show and edit; never touch one the user already set.
	for k, v := range defaultTemplates() {
		if _, ok := c.Presence.Templates[k]; !ok {
			c.Presence.Templates[k] = v
		}
	}
}

// DiscordAppIDPresets returns a map of Discord App ID presets
func DiscordAppIDPresets() map[string]string {
	return map[string]string{
		"League of Legends": constants.DiscordAppIDDefault,
		"League of Kittens": constants.DiscordAppIDKittens,
		"League of Linux":   constants.DiscordAppIDLinux,
	}
}

// TFTAppIDPresets returns the Discord applications offered for Teamfight
// Tactics, besides showing it under the same one as League.
func TFTAppIDPresets() map[string]string {
	return map[string]string{
		"Teamfight Tactics": constants.DiscordAppIDTFT,
		"TFT for Kittens":   constants.DiscordAppIDTFTKittens,
	}
}
