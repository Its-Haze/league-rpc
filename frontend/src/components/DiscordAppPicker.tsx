import { useEffect, useRef, useState } from "react";
import { useDiscordAppName } from "../hooks/useDiscordAppName";
import { CUSTOM_PRESET_VALUE, isCustomAppId, resolveSelectValue } from "../lib/advancedBounds";
import { DISCORD_DEVELOPER_PORTAL_URL, openExternal } from "../lib/links";
import { DebouncedTextField, Field, Select } from "./ui";

export interface DiscordAppPickerProps {
  /** Prefix for the ids of the fields inside, unique per page. */
  idPrefix: string;
  label: string;
  hint: string;
  value: string;
  presets: Record<string, string | undefined>;
  /** Undefined while defaults load, which hides the reset button. */
  defaultValue?: string;
  /** What Custom starts from when value is blank. */
  customStart?: string;
  onChange: (appId: string) => void;
}

// Picks a Discord application from presets or a pasted Application ID. Shared
// by League's setting and Teamfight Tactics' own.
export function DiscordAppPicker({
  idPrefix,
  label,
  hint,
  value,
  presets,
  defaultValue,
  customStart = "",
  onChange,
}: DiscordAppPickerProps) {
  // null means "not editing custom yet"; once the user types, even an empty
  // string sticks, so clearing the field to retype it doesn't snap back.
  const [customAppId, setCustomAppId] = useState<string | null>(null);
  // The user's own last custom id, independent of whatever preset is active
  const lastCustomAppIdRef = useRef<string>("");

  const selectValue = resolveSelectValue(value, presets, customAppId !== null);
  const isCustom = selectValue === CUSTOM_PRESET_VALUE;
  const customValue = customAppId ?? value;
  const resolvedName = useDiscordAppName(isCustom ? customValue.trim() : "");
  const invalid = isCustom && customValue.trim() === "";

  useEffect(() => {
    if (isCustomAppId(value, presets)) lastCustomAppIdRef.current = value;
  }, [value, presets]);

  const options = [
    ...Object.keys(presets).map((name) => ({ value: name, label: name })),
    { value: CUSTOM_PRESET_VALUE, label: "Custom" },
  ];

  function change(next: string) {
    if (next !== value) onChange(next);
  }

  function handlePresetChange(name: string) {
    if (name === CUSTOM_PRESET_VALUE) {
      // Picking Custom again means "use my custom id", live, right away.
      const restored = lastCustomAppIdRef.current || value || customStart;
      setCustomAppId(restored);
      change(restored);
      return;
    }
    setCustomAppId(null);
    const id = presets[name];
    if (id !== undefined) change(id);
  }

  function handleCustomCommit(text: string) {
    setCustomAppId(text);
    if (text.trim() !== "") change(text.trim());
  }

  function handleReset() {
    if (defaultValue === undefined) return;
    setCustomAppId(null);
    change(defaultValue);
  }

  return (
    <>
      <Field
        id={`${idPrefix}-preset`}
        label={label}
        hint={hint}
        onReset={defaultValue === undefined ? undefined : handleReset}
        isDefault={defaultValue === undefined || value === defaultValue}
      >
        <Select value={selectValue} onValueChange={handlePresetChange} options={options} aria-label={label} />
      </Field>
      {isCustom && (
        <>
          <Field id={`${idPrefix}-custom`} label="Application ID">
            <DebouncedTextField
              id={`${idPrefix}-custom`}
              value={customValue}
              onCommit={handleCustomCommit}
              className="border-border bg-surface-raised text-text rounded-sm border px-3 py-1.5 text-sm"
              aria-invalid={invalid}
            />
          </Field>
          {resolvedName && (
            <p className="text-muted text-right text-xs">
              Resolves to <span className="text-text font-medium">{resolvedName}</span>
            </p>
          )}
          <CustomAppIdTutorial />
        </>
      )}
      {invalid && <p className="text-danger text-xs">Discord Application ID must not be empty.</p>}
    </>
  );
}

// A collapsed-by-default walkthrough for getting a custom Discord
// Application ID, for users who don't already have one lying around.
function CustomAppIdTutorial() {
  return (
    <details className="text-muted text-xs">
      <summary className="text-muted hover:text-text select-none font-medium">
        How do I get a custom Application ID?
      </summary>
      <ol className="mt-2 list-decimal space-y-1 pl-4">
        <li>
          Open the{" "}
          <a
            href={DISCORD_DEVELOPER_PORTAL_URL}
            onClick={(e) => {
              e.preventDefault();
              openExternal(DISCORD_DEVELOPER_PORTAL_URL);
            }}
            className="text-accent underline"
          >
            Discord Developer Portal
          </a>{" "}
          and sign in with your Discord account.
        </li>
        <li>Click "New Application", give it a name, and create it.</li>
        <li>On the app's "General Information" page, copy the "Application ID".</li>
        <li>Paste that ID into the field above.</li>
      </ol>
    </details>
  );
}
