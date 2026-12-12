package config

import (
	"encoding/json"
	"fmt"

	"github.com/its-haze/league-rpc/pkg/constants"
)

// migrationStep rewrites a raw config file from one schema version to the next.
// Steps chain, so each one only has to know about the version it upgrades from.
type migrationStep func(raw []byte) ([]byte, error)

// migrations[v] upgrades a file written at schema version v to v+1. v1 is the
// first released schema, so no file predates it.
var migrations = map[int]migrationStep{
	1: splitOutTFT,
	2: splitOutTFTApp,
	3: tacticianToggleToImage,
}

// splitOutTFT gives TFT its own settings, seeded from the shared ones it used
// until now so nobody's presence changes with the update.
func splitOutTFT(raw []byte) ([]byte, error) {
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, fmt.Errorf("reading the v1 config: %w", err)
	}

	display := child(child(tree, "display"), "default")
	presence := child(tree, "presence")
	tree["tft"] = map[string]any{
		"enabled":        true,
		"show_tactician": true,
		"show_rank":      flag(display, "show_rank"),
		"show_stats":     flag(display, "show_stats"),
		"show_emojis":    flag(presence, "show_emojis"),
		"show_in_client": flag(presence, "show_in_client"),
	}

	// Only wording the user changed is carried over; an untouched default is
	// left out so loading fills in the TFT one.
	v1Defaults := map[string][2]string{
		"in-client": {"{emoji}  {availability}", "In Client"},
		"lobby":     {"{queue}", "In Lobby ({players}/{max_players})"},
		"queue":     {"{queue}", "In Queue"},
	}
	templates := child(presence, "templates")
	for from, def := range v1Defaults {
		pair := child(templates, from)
		if pair == nil || (pair["details"] == def[0] && pair["state"] == def[1]) {
			continue
		}
		templates["tft-"+from] = map[string]any{"details": pair["details"], "state": pair["state"]}
	}

	// The TFT client doesn't report level, so the old default would read "lvl:".
	if pair := child(templates, "tft-in-game"); pair != nil && pair["state"] == "In Game \u00b7 lvl: {level}" {
		pair["state"] = "In Game \u00b7 {stats}"
	}

	tree["schema_version"] = 2
	return json.Marshal(tree)
}

// splitOutTFTApp gives TFT its own Discord application. Anyone who moved off
// the default one keeps their choice, or gets its Teamfight Tactics version.
func splitOutTFTApp(raw []byte) ([]byte, error) {
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, fmt.Errorf("reading the v2 config: %w", err)
	}

	appID, _ := tree["discord_app_id"].(string)
	if appID != "" && appID != constants.DiscordAppIDDefault {
		tft := child(tree, "tft")
		if tft == nil {
			tft = map[string]any{}
			tree["tft"] = tft
		}
		tft["discord_app_id"] = ""
		if appID == constants.DiscordAppIDKittens {
			tft["discord_app_id"] = constants.DiscordAppIDTFTKittens
		}
	}

	tree["schema_version"] = 3
	return json.Marshal(tree)
}

// tacticianToggleToImage turns the old "show tactician" switch into the choice
// of TFT main image. Every other image setting starts at its default.
func tacticianToggleToImage(raw []byte) ([]byte, error) {
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, fmt.Errorf("reading the v3 config: %w", err)
	}

	if tft := child(tree, "tft"); tft != nil {
		if shown, ok := tft["show_tactician"].(bool); ok && !shown {
			tft["main_image"] = map[string]any{"source": ImageTFTLogo}
		}
		delete(tft, "show_tactician")
	}

	tree["schema_version"] = 4
	return json.Marshal(tree)
}

// child returns the object under key, or nil when it isn't one.
func child(tree map[string]any, key string) map[string]any {
	object, _ := tree[key].(map[string]any)
	return object
}

// flag reads a boolean the way v1 did: a missing one is false.
func flag(tree map[string]any, key string) bool {
	on, _ := tree[key].(bool)
	return on
}

// schemaVersionOf reports the schema_version recorded in raw. A missing or
// unparseable field reads as 0.
func schemaVersionOf(raw []byte) int {
	var probe struct {
		SchemaVersion int `json:"schema_version"`
	}
	_ = json.Unmarshal(raw, &probe)
	return probe.SchemaVersion
}

// migrateToCurrent walks raw up to CurrentSchemaVersion a step at a time. A
// version with no registered step ends the walk instead of failing.
func migrateToCurrent(raw []byte) ([]byte, bool, error) {
	changed := false
	for version := schemaVersionOf(raw); version < CurrentSchemaVersion; version++ {
		step, ok := migrations[version]
		if !ok {
			break
		}
		next, err := step(raw)
		if err != nil {
			return nil, false, err
		}
		raw, changed = next, true
	}
	return raw, changed, nil
}
