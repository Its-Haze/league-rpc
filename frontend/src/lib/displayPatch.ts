import type { Config, TFTConfig } from "../../bindings/github.com/its-haze/league-rpc/internal/config/models";

// Pure patch builders for the global display defaults, shared by the Display
// screen and the onboarding walkthrough's "display" step.

export function withShowRank(cfg: Config, enabled: boolean): Partial<Config> {
  return { display: { ...cfg.display, default: { ...cfg.display.default, show_rank: enabled } } };
}

export function withShowStats(cfg: Config, enabled: boolean): Partial<Config> {
  return { display: { ...cfg.display, default: { ...cfg.display.default, show_stats: enabled } } };
}

export function withShowEmojis(cfg: Config, enabled: boolean): Partial<Config> {
  return { presence: { ...cfg.presence, show_emojis: enabled } };
}

export function withShowInClient(cfg: Config, enabled: boolean): Partial<Config> {
  return { presence: { ...cfg.presence, show_in_client: enabled } };
}

export function withTFT(cfg: Config, change: Partial<TFTConfig>): Partial<Config> {
  return { tft: { ...cfg.tft, ...change } };
}
