import { useEffect, useState } from "react";
import { GetDisplayPreview } from "../../bindings/github.com/its-haze/league-rpc/cmd/league-rpc-gui/guiservice";
import type { DisplayPreview } from "../../bindings/github.com/its-haze/league-rpc/internal/app/models";
import type { Config } from "../../bindings/github.com/its-haze/league-rpc/internal/config/models";
import type { PresenceContext } from "../lib/presenceContexts";

// What Discord would show for ctx under each of cfgs, in the same order. The
// caller memoizes cfgs, or every render asks again.
export function useDisplayPreviews(ctx: PresenceContext, cfgs: Config[]): DisplayPreview[] {
  const [previews, setPreviews] = useState<DisplayPreview[]>([]);

  useEffect(() => {
    let cancelled = false;
    Promise.all(
      cfgs.map((cfg) => GetDisplayPreview(ctx, cfg.presence.templates?.[ctx] ?? { details: "", state: "" }, cfg)),
    )
      .then((p) => {
        if (!cancelled) setPreviews(p);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [ctx, cfgs]);

  return previews;
}
