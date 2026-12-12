import { useEffect, useRef, useState } from "react";
import {
  GetDisplayPreview,
  GetTemplateTokens,
} from "../../../../bindings/github.com/its-haze/league-rpc/cmd/league-rpc-gui/guiservice";
import type { DisplayPreview } from "../../../../bindings/github.com/its-haze/league-rpc/internal/app/models";
import type { Config, TemplatePair } from "../../../../bindings/github.com/its-haze/league-rpc/internal/config/models";
import { useDebouncedValue } from "../../../hooks/useDebouncedValue";
import type { PresenceContext } from "../../../lib/presenceContexts";
import { DiscordPresenceCard } from "../../DiscordPresenceCard";
import { Field } from "../../ui";

// How long to wait after the last keystroke before persisting the template
// and re-running the preview, so typing doesn't save/round-trip every key.
const COMMIT_DELAY_MS = 400;

export interface TemplateEditorProps {
  ctx: PresenceContext;
  value: TemplatePair;
  onChange: (next: TemplatePair) => void;
  /** The settings the preview renders under, the same way a real send would. */
  cfg: Config;
  /** The built-in details/state pair for ctx, for the per-line reset button.
   * Undefined while defaults haven't loaded yet, which just hides the button. */
  defaultValue?: TemplatePair;
}

// One presence context's editor: details/state text fields, a live preview
// rendered through the real template engine, and a token reference.
export function TemplateEditor({ ctx, value, onChange, cfg, defaultValue }: TemplateEditorProps) {
  const [tokens, setTokens] = useState<string[]>([]);
  const [preview, setPreview] = useState<DisplayPreview | null>(null);

  // Local draft so typing feels instant; onChange (which persists to the
  // daemon) only fires once the draft settles, via the debounce below.
  const [draft, setDraft] = useState(value);
  // Tracks the last pair *we* committed, so the round-tripped echo of our
  // own write doesn't clobber whatever the user has typed since.
  const lastSent = useRef(value);
  useEffect(() => {
    if (value.details !== lastSent.current.details || value.state !== lastSent.current.state) {
      setDraft(value);
    }
  }, [value]);
  const debouncedDraft = useDebouncedValue(draft, COMMIT_DELAY_MS);
  const mounted = useRef(false);

  useEffect(() => {
    GetTemplateTokens(ctx)
      .then((t) => setTokens(t ?? []))
      .catch(() => {});
  }, [ctx]);

  useEffect(() => {
    if (!mounted.current) {
      mounted.current = true;
      return;
    }
    lastSent.current = debouncedDraft;
    onChange(debouncedDraft);
    // onChange is a new function every render; only a settled draft commits.
  }, [debouncedDraft]);

  useEffect(() => {
    let cancelled = false;
    GetDisplayPreview(ctx, debouncedDraft, cfg)
      .then((p) => {
        if (!cancelled) setPreview(p);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [ctx, debouncedDraft, cfg]);

  const warnings = preview?.warnings ?? [];

  return (
    <div className="flex flex-col gap-4">
      <div className="text-muted text-xs">
        Available tokens: {tokens.length > 0 ? tokens.map((t) => `{${t}}`).join(" ") : "none"}
      </div>

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field
          id={`${ctx}-details`}
          label="Details line"
          stacked
          onReset={defaultValue ? () => setDraft({ ...draft, details: defaultValue.details }) : undefined}
          isDefault={!defaultValue || draft.details === defaultValue.details}
        >
          <input
            id={`${ctx}-details`}
            value={draft.details}
            onChange={(e) => setDraft({ ...draft, details: e.target.value })}
            placeholder="blank uses the built-in default"
            className="border-border bg-surface-raised text-text w-full rounded-sm border px-3 py-1.5 text-sm"
          />
        </Field>
        <Field
          id={`${ctx}-state`}
          label="State line"
          stacked
          onReset={defaultValue ? () => setDraft({ ...draft, state: defaultValue.state }) : undefined}
          isDefault={!defaultValue || draft.state === defaultValue.state}
        >
          <input
            id={`${ctx}-state`}
            value={draft.state}
            onChange={(e) => setDraft({ ...draft, state: e.target.value })}
            placeholder="blank uses the built-in default"
            className="border-border bg-surface-raised text-text w-full rounded-sm border px-3 py-1.5 text-sm"
          />
        </Field>
      </div>

      <div className="border-border flex flex-col gap-2 border-t pt-4">
        <span className="text-muted text-xs font-semibold tracking-wide uppercase">Preview</span>
        <DiscordPresenceCard
          details={preview?.details ?? ""}
          state={preview?.state ?? ""}
          largeImage={preview?.large_image}
          smallImage={preview?.small_image}
        />
        {warnings.length > 0 && (
          <ul className="text-danger text-xs">
            {warnings.map((w) => (
              <li key={w}>{w}</li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
