// The League contexts internal/presence/template knows about, display order.
export const PRESENCE_CONTEXTS = [
  "in-client",
  "lobby",
  "custom-lobby",
  "queue",
  "champ-select",
  "in-game",
  "spectating",
] as const;

// The same for Teamfight Tactics, edited on its own screen.
export const TFT_CONTEXTS = ["tft-in-client", "tft-lobby", "tft-queue", "tft-in-game"] as const;

export type PresenceContext = (typeof PRESENCE_CONTEXTS)[number] | (typeof TFT_CONTEXTS)[number];

export const PRESENCE_CONTEXT_LABELS: Record<PresenceContext, string> = {
  "in-client": "In client",
  lobby: "Lobby",
  "custom-lobby": "Custom game / practice tool",
  queue: "Queue",
  "champ-select": "Champ select",
  "in-game": "In game",
  spectating: "Spectating",
  "tft-in-client": "In client",
  "tft-lobby": "Lobby",
  "tft-queue": "Queue",
  "tft-in-game": "In game",
};

export function isPresenceContext(value: string): value is PresenceContext {
  return ([...PRESENCE_CONTEXTS, ...TFT_CONTEXTS] as readonly string[]).includes(value);
}
