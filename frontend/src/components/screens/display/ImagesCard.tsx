import { EyeOff, Image, ImagePlus } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { CheckImageLink } from "../../../../bindings/github.com/its-haze/league-rpc/cmd/league-rpc-gui/guiservice";
import type { Config, ImageChoice } from "../../../../bindings/github.com/its-haze/league-rpc/internal/config/models";
import { useDisplayPreviews } from "../../../hooks/useDisplayPreview";
import {
  CUSTOM_IMAGE,
  HIDDEN_IMAGE,
  tileConfig,
  type GameImages,
  type ImageSlot,
} from "../../../lib/presenceImages";
import type { PresenceContext } from "../../../lib/presenceContexts";
import { DiscordPresenceCard } from "../../DiscordPresenceCard";
import { DebouncedTextField, Field, SettingsCard } from "../../ui";

export interface ImagesCardProps {
  cfg: Config;
  images: GameImages;
  applyPatch: (patch: Partial<Config>) => Promise<void>;
  /** Extra rows below the two images. */
  children?: ReactNode;
}

// Picks a game's two Discord images, with a preview from before a game and
// one from inside it, since the main image differs between them.
export function ImagesCard({ cfg, images, applyPatch, children }: ImagesCardProps) {
  const prefix = images.before;
  return (
    <SettingsCard icon={Image} title="Discord images" description="The big image on your Discord status, and the small one in its corner.">
      <div className="grid grid-cols-1 gap-3 pt-1 pb-2 sm:grid-cols-2">
        <Preview label="Before a game" ctx={images.before} cfg={cfg} />
        <Preview label="In game" ctx={images.inGame} cfg={cfg} />
      </div>
      <ImagePicker
        id={`${prefix}-main-image`}
        label="Main image"
        slot={images.main}
        ctx={images.before}
        image="large_image"
        cfg={cfg}
        applyPatch={applyPatch}
      />
      <ImagePicker
        id={`${prefix}-corner-image`}
        label="Corner image"
        slot={images.badge}
        ctx={images.before}
        image="small_image"
        cfg={cfg}
        applyPatch={applyPatch}
      />
      {children}
    </SettingsCard>
  );
}

function Preview({ label, ctx, cfg }: { label: string; ctx: PresenceContext; cfg: Config }) {
  const cfgs = useMemo(() => [cfg], [cfg]);
  const [preview] = useDisplayPreviews(ctx, cfgs);
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <span className="text-muted text-xs">{label}</span>
      <DiscordPresenceCard
        details={preview?.details ?? ""}
        state={preview?.state ?? ""}
        largeImage={preview?.large_image}
        smallImage={preview?.small_image}
      />
    </div>
  );
}

interface ImagePickerProps {
  id: string;
  label: string;
  slot: ImageSlot;
  ctx: PresenceContext;
  /** Which image of a preview this slot controls. */
  image: "large_image" | "small_image";
  cfg: Config;
  applyPatch: (patch: Partial<Config>) => Promise<void>;
}

function ImagePicker({ id, label, slot, ctx, image, cfg, applyPatch }: ImagePickerProps) {
  const choice = slot.get(cfg);
  const defaultSource = slot.options[0].source;
  // True from picking "Your own" until a link has been accepted.
  const [enteringLink, setEnteringLink] = useState(false);
  const selected = enteringLink ? CUSTOM_IMAGE : choice.source;

  const note = slot.note?.(cfg);

  const tileConfigs = useMemo(() => slot.options.map((o) => tileConfig(cfg, slot, o.source)), [cfg, slot]);
  const tiles = useDisplayPreviews(ctx, tileConfigs);

  function save(next: ImageChoice) {
    void applyPatch(slot.set(cfg, next));
  }

  function pick(source: string) {
    const needsLink = source === CUSTOM_IMAGE && choice.url === "";
    setEnteringLink(needsLink);
    if (!needsLink && source !== choice.source) save({ ...choice, source });
  }

  return (
    <Field
      id={id}
      label={label}
      hint={slot.hint}
      stacked
      onReset={() => pick(defaultSource)}
      isDefault={selected === defaultSource}
    >
      <div id={id} role="radiogroup" aria-label={label} className="flex flex-wrap gap-2">
        {slot.options.map((option, i) => (
          <ImageTile
            key={option.source}
            label={option.label}
            source={option.source}
            image={option.source === CUSTOM_IMAGE ? choice.url : tiles[i]?.[image]}
            round={image === "small_image"}
            selected={selected === option.source}
            onSelect={() => pick(option.source)}
          />
        ))}
      </div>
      {selected === CUSTOM_IMAGE && (
        <ImageLink
          id={`${id}-link`}
          label={`${label} link`}
          value={choice.url}
          onAccept={(url) => {
            setEnteringLink(false);
            save({ source: CUSTOM_IMAGE, url });
          }}
        />
      )}
      {note && <p className="text-accent text-xs">{note}</p>}
    </Field>
  );
}

interface ImageTileProps {
  label: string;
  source: string;
  image?: string;
  round: boolean;
  selected: boolean;
  onSelect: () => void;
}

function ImageTile({ label, source, image, round, selected, onSelect }: ImageTileProps) {
  const shape = round ? "rounded-full" : "rounded-md";
  const Icon = source === HIDDEN_IMAGE ? EyeOff : ImagePlus;
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onSelect}
      className={
        "focus-visible:outline-accent flex w-24 flex-col items-center gap-2 rounded-md border p-2.5 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 " +
        (selected ? "border-accent-border bg-accent-bg" : "border-border bg-surface-raised")
      }
    >
      {image ? (
        <img src={image} alt="" className={`size-12 object-cover ${shape}`} />
      ) : (
        <span className={`border-border text-muted flex size-12 items-center justify-center border border-dashed ${shape}`}>
          <Icon className="size-5" />
        </span>
      )}
      <span className="text-center text-xs leading-tight">{label}</span>
    </button>
  );
}

interface ImageLinkProps {
  id: string;
  label: string;
  value: string;
  onAccept: (url: string) => void;
}

// The link field. A link is only handed on once it's known to be an image, so
// the image already in use stays up until then.
function ImageLink({ id, label, value, onAccept }: ImageLinkProps) {
  const [checking, setChecking] = useState(false);
  const [problem, setProblem] = useState("");
  const [warning, setWarning] = useState("");
  // Bumped per check, and on unmount, so a slow answer can't beat a newer one.
  const latest = useRef(0);
  useEffect(() => () => void latest.current++, []);
  // The check outlives a render, and settings may change while it runs.
  const accept = useRef(onAccept);
  accept.current = onAccept;

  async function check(text: string) {
    const link = text.trim();
    const run = ++latest.current;
    setProblem("");
    setWarning("");
    setChecking(link !== "");
    if (link === "") return;

    const result = await CheckImageLink(link).catch(() => ({ problem: "Couldn't check that link, so try again.", warning: "" }));
    if (run !== latest.current) return;
    setChecking(false);
    setProblem(result.problem);
    setWarning(result.warning);
    if (!result.problem) accept.current(link);
  }

  return (
    <div className="flex flex-col gap-1 pt-1">
      <DebouncedTextField
        id={id}
        value={value}
        onCommit={(text) => void check(text)}
        placeholder="https://example.com/my-cat.gif"
        aria-label={label}
        aria-invalid={problem !== ""}
        className="border-border bg-surface-raised text-text w-full rounded-sm border px-3 py-1.5 text-sm"
      />
      <span aria-live="polite" className={`text-xs ${problem ? "text-danger" : "text-muted"}`}>
        {checking
          ? "Checking the link…"
          : problem
            ? `${problem} Your current image stays until a link works.`
            : warning || "A link to an image or GIF. Anyone who sees your profile sees it."}
      </span>
    </div>
  );
}
