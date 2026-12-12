import { Unlink } from "lucide-react";
import { createExternalStore } from "../../../hooks/createExternalStore";
import { DISCORD_UNLINK_STEPS } from "../../../lib/discordLink";
import { Button, SettingsCard } from "../../ui";

// Module-wide so leaving Home and coming back keeps the hint collapsed.
const collapsed = createExternalStore(false, () => {});

export interface DiscordLinkNoticeProps {
  linked: boolean;
}

// Shown while the Riot account is linked to Discord. It collapses rather than
// closes: the link stays a problem until it is removed, so the fix stays findable.
export function DiscordLinkNotice({ linked }: DiscordLinkNoticeProps) {
  const isCollapsed = collapsed.useValue();
  if (!linked) return null;

  if (isCollapsed) {
    return (
      <section className="border-border bg-surface flex items-center justify-between gap-4 rounded-lg border px-6 py-3">
        <div className="text-muted flex items-center gap-3 text-sm">
          <Unlink className="size-4 shrink-0" />
          <p>Status still switching? Your Riot account is linked to Discord.</p>
        </div>
        <Button variant="ghost" className="shrink-0" onClick={() => collapsed.set(false)}>
          Show steps
        </Button>
      </section>
    );
  }

  return (
    <SettingsCard
      highlighted
      icon={Unlink}
      title="Is your Discord status switching back and forth?"
      description="Your Riot account is linked to Discord, so Riot shows its own League status on top of this one. Remove the link and only League RPC's is left."
      action={<Button onClick={() => collapsed.set(true)}>Hide</Button>}
    >
      <ol className="flex flex-col gap-2 py-1 text-sm">
        {DISCORD_UNLINK_STEPS.map((step, i) => (
          <li key={step} className="flex items-center gap-3">
            <span
              aria-hidden
              className="border-accent-border text-accent flex size-6 shrink-0 items-center justify-center rounded-full border text-xs font-semibold"
            >
              {i + 1}
            </span>
            {step}
          </li>
        ))}
      </ol>
      <p className="text-muted pt-1 text-xs">
        This message goes away by itself once you're done. You'll lose Discord features inside the Riot and League
        clients, and you can link the two again whenever you like.
      </p>
    </SettingsCard>
  );
}
