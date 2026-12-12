package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/its-haze/league-rpc/pkg/constants"
)

// withMigrations swaps the step table for the duration of a test.
func withMigrations(t *testing.T, steps map[int]migrationStep) {
	t.Helper()
	original := migrations
	migrations = steps
	t.Cleanup(func() { migrations = original })
}

func writeConfigFile(t *testing.T, body string) string {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	path, _ := GetConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Every version below the current one needs a step, or a file written by an
// older build stops mid-walk and loads with the wrong shape.
func TestMigrations_CoverEveryVersionBelowCurrent(t *testing.T) {
	for version := 1; version < CurrentSchemaVersion; version++ {
		if _, ok := migrations[version]; !ok {
			t.Errorf("no migration registered for schema v%d -> v%d", version, version+1)
		}
	}
}

func TestLoad_RunsRegisteredStepsAndWritesTheUpgradeBack(t *testing.T) {
	withMigrations(t, map[int]migrationStep{
		0: func(raw []byte) ([]byte, error) {
			var c Config
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, err
			}
			c.DiscordAppID = "upgraded"
			return json.Marshal(c)
		},
	})

	path := writeConfigFile(t, `{"discord_app_id": "original", "theme": "dark"}`)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.DiscordAppID != "upgraded" {
		t.Errorf("DiscordAppID = %q, want the migrated value", got.DiscordAppID)
	}
	if got.SchemaVersion != CurrentSchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", got.SchemaVersion, CurrentSchemaVersion)
	}

	raw, _ := os.ReadFile(path)
	if schemaVersionOf(raw) != CurrentSchemaVersion {
		t.Fatalf("upgrade was not written back: %s", raw)
	}
}

func TestMigrateToCurrent_StopsAtAMissingStep(t *testing.T) {
	withMigrations(t, map[int]migrationStep{})

	raw := []byte(`{"discord_app_id": "999"}`)
	got, changed, err := migrateToCurrent(raw)
	if err != nil {
		t.Fatalf("migrateToCurrent: %v", err)
	}
	if changed {
		t.Error("changed = true with no steps registered")
	}
	if string(got) != string(raw) {
		t.Errorf("raw was rewritten: %s", got)
	}
}

func TestLoad_ReportsAFailingStep(t *testing.T) {
	boom := errors.New("boom")
	withMigrations(t, map[int]migrationStep{
		0: func([]byte) ([]byte, error) { return nil, boom },
	})

	writeConfigFile(t, `{"discord_app_id": "999"}`)

	if _, err := Load(); !errors.Is(err, boom) {
		t.Fatalf("Load error = %v, want it to wrap %v", err, boom)
	}
}

func TestLoad_V1SeedsTFTFromTheSharedSettings(t *testing.T) {
	path := writeConfigFile(t, `{
		"schema_version": 1, "discord_app_id": "999", "theme": "dark", "onboarding_complete": true,
		"display": {"default": {"show_rank": false, "show_stats": true}},
		"presence": {"show_emojis": false, "show_in_client": true, "templates": {
			"in-client": {"details": "{emoji}  {availability}", "state": "In Client"},
			"lobby": {"details": "{queue}", "state": "waiting for friends"},
			"queue": {"details": "{queue}", "state": "In Queue"},
			"tft-in-game": {"details": "{queue}", "state": "In Game · lvl: {level}"}
		}}
	}`)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := TFTConfig{Enabled: true, ShowTactician: true, ShowRank: false, ShowStats: true, ShowEmojis: false, ShowInClient: true}
	if got.TFT != want {
		t.Errorf("TFT = %+v, want %+v", got.TFT, want)
	}
	if got.Theme != "dark" || !got.OnboardingComplete || got.Display.Default.ShowRank {
		t.Errorf("unrelated settings changed: %+v", got)
	}
	for ctx, state := range map[string]string{
		"lobby":         "waiting for friends",
		"tft-lobby":     "waiting for friends",
		"tft-in-client": "In Teamfight Tactics",
		"tft-queue":     "In Queue",
		"tft-in-game":   "In Game · {stats}",
	} {
		if got.Presence.Templates[ctx].State != state {
			t.Errorf("template %s state = %q, want %q", ctx, got.Presence.Templates[ctx].State, state)
		}
	}

	raw, _ := os.ReadFile(path)
	if schemaVersionOf(raw) != CurrentSchemaVersion {
		t.Error("the upgrade was not written back")
	}
}

func TestLoad_V1KeepsCustomTFTText(t *testing.T) {
	writeConfigFile(t, `{"schema_version": 1, "discord_app_id": "999",
		"presence": {"templates": {"tft-in-game": {"details": "{queue}", "state": "rolling at {level}"}}}}`)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if state := got.Presence.Templates["tft-in-game"].State; state != "rolling at {level}" {
		t.Errorf("state = %q, want the user's own text", state)
	}
}

func TestLoad_V2WithoutTFTBlockKeepsTFTOn(t *testing.T) {
	writeConfigFile(t, `{"schema_version": 2, "discord_app_id": "999"}`)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := defaultTFTConfig()
	want.DiscordAppID = "" // a custom League app is kept for TFT too
	if got.TFT != want {
		t.Errorf("TFT = %+v, want %+v", got.TFT, want)
	}
}

func TestLoad_V2KeepsAChosenAppForBothGames(t *testing.T) {
	writeConfigFile(t, `{"schema_version": 2, "discord_app_id": "999", "tft": {"enabled": true, "show_rank": false}}`)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.DiscordAppID != "999" || got.TFTAppID() != "999" {
		t.Errorf("League app = %q, TFT app = %q, want 999 for both", got.DiscordAppID, got.TFTAppID())
	}
	if got.TFT.ShowRank || !got.TFT.Enabled {
		t.Errorf("other TFT settings changed: %+v", got.TFT)
	}
}

func TestLoad_V2PresetsGetTheirTFTVersion(t *testing.T) {
	for league, want := range map[string]string{
		constants.DiscordAppIDDefault: constants.DiscordAppIDTFT,
		constants.DiscordAppIDKittens: constants.DiscordAppIDTFTKittens,
		constants.DiscordAppIDLinux:   constants.DiscordAppIDLinux,
	} {
		writeConfigFile(t, `{"schema_version": 2, "discord_app_id": "`+league+`", "tft": {"enabled": true}}`)
		got, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got.DiscordAppID != league || got.TFTAppID() != want {
			t.Errorf("from %s: League app = %q, TFT app = %q, want TFT %q", league, got.DiscordAppID, got.TFTAppID(), want)
		}
	}
}
