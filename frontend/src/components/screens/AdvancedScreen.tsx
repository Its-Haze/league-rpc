import { AppWindow, Bug, Gauge, RotateCcw } from "lucide-react";
import { useEffect, useState } from "react";
import { useConfigBounds } from "../../hooks/useConfigBounds";
import { useDefaultConfig } from "../../hooks/useDefaultConfig";
import { usePresets } from "../../hooks/usePresets";
import { useSettings } from "../../hooks/useSettings";
import { formatIntervalSeconds, type Bounds } from "../../lib/advancedBounds";
import { DiscordAppPicker } from "../DiscordAppPicker";
import { SettingsCard, Toggle } from "../ui";

// The Advanced section: Discord App ID (preset or custom), the two tuning
// intervals clamped to the config package's bounds, and debug logging.
export function AdvancedScreen() {
  const { cfg, error, applyPatch } = useSettings();
  const defaults = useDefaultConfig();
  const presets = usePresets();
  const bounds = useConfigBounds();

  if (!cfg) {
    return <p className="text-muted text-sm">Loading settings…</p>;
  }

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-xl font-semibold">Advanced</h1>
      {error && <p className="text-danger text-sm">{error}</p>}

      <SettingsCard
        icon={AppWindow}
        title="Discord application"
        description="Which app your League presence appears under, including its name and icon on your profile. Teamfight Tactics has its own on the TFT page."
      >
        <DiscordAppPicker
          idPrefix="app-id"
          label="Application"
          hint="Pick a preset, or point it at your own Discord app"
          value={cfg.discord_app_id}
          presets={presets}
          defaultValue={defaults?.discord_app_id}
          onChange={(id) => void applyPatch({ discord_app_id: id })}
        />
      </SettingsCard>

      <SettingsCard
        icon={Gauge}
        title="Update speed"
        description="How often League RPC refreshes what Discord shows. Faster feels more live, slower is lighter on your PC."
      >
        <div className="flex flex-col gap-4 pt-1">
          <IntervalSlider
            id="update-interval"
            label="Discord status"
            description="How quickly your status updates when your queue, rank, or game changes."
            bounds={bounds.updateInterval}
            value={cfg.advanced.update_interval}
            defaultValue={defaults?.advanced.update_interval}
            onCommit={(v) => void applyPatch({ advanced: { ...cfg.advanced, update_interval: v } })}
          />
          <IntervalSlider
            id="stats-interval"
            label="In-game stats"
            description="How often your KDA and creep score refresh while you're in a game."
            bounds={bounds.statsPollingInterval}
            value={cfg.advanced.stats_polling_interval}
            defaultValue={defaults?.advanced.stats_polling_interval}
            onCommit={(v) => void applyPatch({ advanced: { ...cfg.advanced, stats_polling_interval: v } })}
          />
        </div>
      </SettingsCard>

      <SettingsCard
        icon={Bug}
        title="Debug logging"
        description="Writes far more detail to the log file, for when you're chasing a problem. Takes effect immediately."
        onReset={
          defaults ? () => void applyPatch({ advanced: { ...cfg.advanced, debug_mode: defaults.advanced.debug_mode } }) : undefined
        }
        isDefault={!defaults || cfg.advanced.debug_mode === defaults.advanced.debug_mode}
        action={
          <Toggle
            id="debug-mode"
            checked={cfg.advanced.debug_mode}
            onCheckedChange={(v) => void applyPatch({ advanced: { ...cfg.advanced, debug_mode: v } })}
            label="Debug logging"
          />
        }
      />
    </div>
  );
}

interface IntervalSliderProps {
  id: string;
  label: string;
  description: string;
  bounds: Bounds;
  value: number;
  /** The built-in default in ms, for the reset button. Undefined while
   * defaults haven't loaded yet, which just hides the button. */
  defaultValue?: number;
  onCommit: (ms: number) => void;
}

// A plain-language slider for a millisecond interval: shows seconds instead
// of raw milliseconds, and only persists once the drag or keypress ends.
function IntervalSlider({ id, label, description, bounds, value, defaultValue, onCommit }: IntervalSliderProps) {
  const [draft, setDraft] = useState(value);

  useEffect(() => setDraft(value), [value]);

  function commit() {
    if (draft !== value) onCommit(draft);
  }

  function reset() {
    if (defaultValue === undefined) return;
    setDraft(defaultValue);
    if (defaultValue !== value) onCommit(defaultValue);
  }

  const isDefault = defaultValue === undefined || draft === defaultValue;

  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center justify-between gap-4">
        <label htmlFor={id} className="text-sm">
          {label}
        </label>
        <div className="flex items-center gap-2">
          <span className="text-accent text-sm font-medium">{formatIntervalSeconds(draft)}</span>
          <button
            type="button"
            onClick={reset}
            title="Reset to default"
            aria-label={`Reset ${label} to default`}
            disabled={isDefault}
            className="text-muted hover:text-text shrink-0 rounded-sm p-1 disabled:pointer-events-none disabled:opacity-0"
          >
            <RotateCcw className="size-3.5" />
          </button>
        </div>
      </div>
      <p className="text-muted text-xs">{description}</p>
      <input
        id={id}
        type="range"
        min={bounds.min}
        max={bounds.max}
        step={100}
        value={draft}
        onChange={(e) => setDraft(Number(e.target.value))}
        onPointerUp={commit}
        onKeyUp={commit}
        className="accent-accent w-full"
      />
      <div className="text-muted flex justify-between text-[11px]">
        <span>Faster</span>
        <span>Slower</span>
      </div>
    </div>
  );
}
