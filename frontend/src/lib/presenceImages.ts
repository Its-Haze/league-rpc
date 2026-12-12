import type { Config, ImageChoice } from "../../bindings/github.com/its-haze/league-rpc/internal/config/models";
import type { PresenceContext } from "./presenceContexts";

export const CUSTOM_IMAGE = "custom";
export const HIDDEN_IMAGE = "hidden";

export interface ImageOption {
  source: string;
  label: string;
}

/** One of a game's two images: its choices, and how to read and write it. */
export interface ImageSlot {
  hint: string;
  options: ImageOption[];
  get: (cfg: Config) => ImageChoice;
  set: (cfg: Config, choice: ImageChoice) => Partial<Config>;
  /** Explains a choice that won't show everywhere, or "" when there's nothing to say. */
  note?: (cfg: Config) => string;
}

export interface GameImages {
  before: PresenceContext;
  inGame: PresenceContext;
  main: ImageSlot;
  badge: ImageSlot;
}

const BADGE_OPTIONS: ImageOption[] = [
  { source: "auto", label: "Automatic" },
  { source: "league_logo", label: "League logo" },
  { source: CUSTOM_IMAGE, label: "Your own" },
  { source: HIDDEN_IMAGE, label: "Hidden" },
];

const BADGE_HINT = "Everywhere, in game too. Your rank emblem takes this spot while Show rank is on.";
const RANK_COVERS_BADGE = "Show rank is on, so your rank emblem still takes this spot in ranked. Turn it off to use this choice everywhere.";

export const LEAGUE_IMAGES: GameImages = {
  before: "lobby",
  inGame: "in-game",
  main: {
    hint: "Client, lobby, queue and champ select. In game it's always your champion.",
    options: [
      { source: "summoner_icon", label: "Summoner icon" },
      { source: "league_logo", label: "League logo" },
      { source: CUSTOM_IMAGE, label: "Your own" },
    ],
    get: (cfg) => cfg.display.main_image,
    set: (cfg, main_image) => ({ display: { ...cfg.display, main_image } }),
  },
  badge: {
    hint: BADGE_HINT,
    options: BADGE_OPTIONS,
    get: (cfg) => cfg.display.badge,
    set: (cfg, badge) => ({ display: { ...cfg.display, badge } }),
    note: (cfg) => (cfg.display.default.show_rank && cfg.display.badge.source !== "auto" ? RANK_COVERS_BADGE : ""),
  },
};

export const TFT_IMAGES: GameImages = {
  before: "tft-lobby",
  inGame: "tft-in-game",
  main: {
    hint: "Your own image shows in client, lobby and queue. In game you'll see your tactician instead.",
    options: [
      { source: "tactician", label: "Tactician" },
      { source: "tft_logo", label: "TFT logo" },
      { source: CUSTOM_IMAGE, label: "Your own" },
    ],
    get: (cfg) => cfg.tft.main_image,
    set: (cfg, main_image) => ({ tft: { ...cfg.tft, main_image } }),
  },
  badge: {
    hint: BADGE_HINT,
    options: BADGE_OPTIONS,
    get: (cfg) => cfg.tft.badge,
    set: (cfg, badge) => ({ tft: { ...cfg.tft, badge } }),
    note: (cfg) => (cfg.tft.show_rank && cfg.tft.badge.source !== "auto" ? RANK_COVERS_BADGE : ""),
  },
};

// cfg as it would be with source picked, for drawing that choice's tile. Rank
// is off so a badge tile shows the badge and not the emblem covering it.
export function tileConfig(cfg: Config, slot: ImageSlot, source: string): Config {
  const next = { ...cfg, ...slot.set(cfg, { ...slot.get(cfg), source }) };
  return {
    ...next,
    display: { ...next.display, default: { ...next.display.default, show_rank: false } },
    tft: { ...next.tft, show_rank: false },
  };
}
