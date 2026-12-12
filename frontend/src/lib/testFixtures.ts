import type { Config } from "../../bindings/github.com/its-haze/league-rpc/internal/config/models";

// A representative Config tree for pure-logic tests; not the source of truth
// for defaults (internal/config.DefaultConfig() is), just a fixture shape.
export function DefaultConfig(): Config {
  return {
    schema_version: 4,
    discord_app_id: "1194034071588851783",
    theme: "system",
    onboarding_complete: false,
    display: {
      default: { show_rank: true, show_stats: true },
      main_image: { source: "summoner_icon", url: "" },
      badge: { source: "auto", url: "" },
      logo_style: "classic",
    },
    presence: {
      show_emojis: true,
      show_in_client: true,
      templates: {
        "in-client": { details: "{emoji}  {availability}", state: "In Client" },
        lobby: { details: "{queue}", state: "In Lobby ({players}/{max_players})" },
        "custom-lobby": { details: "{queue}", state: "In Lobby" },
        queue: { details: "{queue}", state: "In Queue" },
        "champ-select": { details: "{queue}", state: "In Champ Select" },
        "in-game": { details: "{queue}", state: "In Game · {stats}" },
        spectating: { details: "{mode}", state: "Spectating" },
        "tft-in-client": { details: "{emoji}  {availability}", state: "In Teamfight Tactics" },
        "tft-lobby": { details: "{queue}", state: "In Lobby ({players}/{max_players})" },
        "tft-queue": { details: "{queue}", state: "In Queue" },
        "tft-in-game": { details: "{queue}", state: "In Game · {stats}" },
      },
    },
    tft: {
      enabled: true,
      show_rank: true,
      show_stats: true,
      show_emojis: true,
      show_in_client: true,
      discord_app_id: "1581373877542588637",
      main_image: { source: "tactician", url: "" },
      badge: { source: "auto", url: "" },
    },
    behavior: {
      launch_at_startup: false,
      close_action: "ask",
      notify_updates: true,
    },
    advanced: {
      update_interval: 1500,
      stats_polling_interval: 3000,
      debug_mode: false,
    },
  };
}
