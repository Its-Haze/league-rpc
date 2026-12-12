import { GetPresets, GetTFTPresets } from "../../bindings/github.com/its-haze/league-rpc/cmd/league-rpc-gui/guiservice";
import { withSameAsLeague, type AppPresets } from "../lib/advancedBounds";
import { createExternalStore } from "./createExternalStore";

// Presets are static for the app's lifetime, so each list is fetched once and
// shared, rather than re-fetched on every screen remount.
const league = createExternalStore<AppPresets>({}, () => {
  GetPresets()
    .then((p) => league.set(p ?? {}))
    .catch(() => {});
});

const tft = createExternalStore<AppPresets>(withSameAsLeague({}), () => {
  GetTFTPresets()
    .then((p) => tft.set(withSameAsLeague(p ?? {})))
    .catch(() => {});
});

export function usePresets(): AppPresets {
  return league.useValue();
}

export function useTFTPresets(): AppPresets {
  return tft.useValue();
}
