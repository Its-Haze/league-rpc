import { AppWindow, Eye, Hexagon, MessageSquareText } from "lucide-react";
import type { TemplatePair, TFTConfig } from "../../../bindings/github.com/its-haze/league-rpc/internal/config/models";
import { useDefaultConfig } from "../../hooks/useDefaultConfig";
import { useDiscordAppName } from "../../hooks/useDiscordAppName";
import { useTFTPresets } from "../../hooks/usePresets";
import { useSettings } from "../../hooks/useSettings";
import { withTFT } from "../../lib/displayPatch";
import { PRESENCE_CONTEXT_LABELS, TFT_CONTEXTS } from "../../lib/presenceContexts";
import { DiscordAppPicker } from "../DiscordAppPicker";
import { Field, SettingsCard, Tabs, Toggle } from "../ui";
import { TemplateEditor } from "./display/TemplateEditor";

const TOGGLES: { key: Exclude<keyof TFTConfig, "discord_app_id">; label: string; hint: string }[] = [
  { key: "show_tactician", label: "Show tactician", hint: "Your equipped tactician as the big picture, updated when you swap" },
  { key: "show_rank", label: "Show rank", hint: "Rank emblem. The TFT client doesn't share LP" },
  { key: "show_stats", label: "Show stats", hint: "Health and placement, updated when each fight starts" },
  { key: "show_emojis", label: "Show status emojis", hint: "Online/away indicator" },
  { key: "show_in_client", label: "Show presence while in client", hint: "Keeps your status up between matches, not only during one" },
];

// The TFT section: the same shape as Display, with Teamfight Tactics' own
// toggles and text so neither game's settings affect the other.
export function TFTScreen() {
  const { cfg, error, applyPatch } = useSettings();
  const defaults = useDefaultConfig();
  const presets = useTFTPresets();
  const leagueAppName = useDiscordAppName(cfg?.discord_app_id ?? "");

  if (!cfg) {
    return <p className="text-muted text-sm">Loading settings…</p>;
  }

  const { tft } = cfg;

  function setTemplate(ctx: string, next: TemplatePair) {
    void applyPatch({
      presence: { ...cfg!.presence, templates: { ...cfg!.presence.templates, [ctx]: next } },
    });
  }

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-xl font-semibold">Teamfight Tactics</h1>
      {error && <p className="text-danger text-sm">{error}</p>}

      <SettingsCard
        icon={Hexagon}
        title="Show Teamfight Tactics"
        description="If League is open too, whichever game is further along is the one shown."
        onReset={defaults ? () => void applyPatch(withTFT(cfg, { enabled: defaults.tft.enabled })) : undefined}
        isDefault={!defaults || tft.enabled === defaults.tft.enabled}
        action={
          <Toggle
            id="tft-enabled"
            checked={tft.enabled}
            onCheckedChange={(v) => void applyPatch(withTFT(cfg, { enabled: v }))}
            label="Show Teamfight Tactics"
          />
        }
      />

      {tft.enabled && (
        <>
          <SettingsCard
            icon={Eye}
            title="What your status shows"
            description="These only apply to Teamfight Tactics."
          >
            {TOGGLES.map(({ key, label, hint }) => (
              <Field
                key={key}
                id={`tft-${key}`}
                label={label}
                hint={hint}
                onReset={defaults ? () => void applyPatch(withTFT(cfg, { [key]: defaults.tft[key] })) : undefined}
                isDefault={!defaults || tft[key] === defaults.tft[key]}
              >
                <Toggle
                  id={`tft-${key}`}
                  checked={tft[key]}
                  onCheckedChange={(v) => void applyPatch(withTFT(cfg, { [key]: v }))}
                  label={label}
                />
              </Field>
            ))}
          </SettingsCard>

          <SettingsCard
            icon={AppWindow}
            title="Discord application"
            description="The name and icon Discord shows while Teamfight Tactics is the game on your profile."
          >
            <DiscordAppPicker
              idPrefix="tft-app-id"
              label="Application"
              hint={
                tft.discord_app_id === "" && leagueAppName
                  ? `Currently ${leagueAppName}`
                  : "Pick a preset, or point it at your own Discord app"
              }
              value={tft.discord_app_id}
              presets={presets}
              defaultValue={defaults?.tft.discord_app_id}
              customStart={cfg.discord_app_id}
              onChange={(id) => void applyPatch(withTFT(cfg, { discord_app_id: id }))}
            />
          </SettingsCard>

          <SettingsCard
            icon={MessageSquareText}
            title="Presence text"
            description="Write your own wording for each situation, or keep the defaults."
          >
            <Tabs
              defaultValue={TFT_CONTEXTS[0]}
              items={TFT_CONTEXTS.map((ctx) => ({
                value: ctx,
                label: PRESENCE_CONTEXT_LABELS[ctx],
                content: (
                  <TemplateEditor
                    ctx={ctx}
                    value={cfg.presence.templates?.[ctx] ?? { details: "", state: "" }}
                    onChange={(next) => setTemplate(ctx, next)}
                    showRank={tft.show_rank}
                    showStats={tft.show_stats}
                    showEmojis={tft.show_emojis}
                    showTactician={tft.show_tactician}
                    defaultValue={defaults?.presence.templates?.[ctx]}
                  />
                ),
              }))}
            />
          </SettingsCard>
        </>
      )}
    </div>
  );
}
