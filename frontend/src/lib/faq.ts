import { AppWindow, EyeOff, Gamepad2, ShieldCheck, type LucideIcon } from "lucide-react";
import { DISCORD_UNLINK_STEPS } from "./discordLink";
import { DISCORD_COMMUNITY_URL, DISCORD_DEVELOPER_PORTAL_URL, GITHUB_REPO_URL } from "./links";

export interface FaqLink {
  label: string;
  href: string;
}

export interface FaqEntry {
  question: string;
  answer: string;
  links?: FaqLink[];
}

export interface FaqGroup {
  id: string;
  title: string;
  icon: LucideIcon;
  entries: FaqEntry[];
}

// Plain data, no JSX: the screen owns rendering, including routing links
// through openExternal so the webview doesn't navigate itself.
export const FAQ_GROUPS: FaqGroup[] = [
  {
    id: "safety",
    title: "Is this safe?",
    icon: ShieldCheck,
    entries: [
      {
        question: "Will this get my account banned?",
        answer:
          "No. It reads endpoints Riot already runs on your own machine, injects nothing and touches no game files. Vanguard has no reason to care.",
      },
      {
        question: "Why does Windows say it's dangerous?",
        answer:
          "It isn't code-signed, so SmartScreen gets twitchy about an .exe it hasn't seen before. That's the whole reason.",
        links: [{ label: "Read the source", href: GITHUB_REPO_URL }],
      },
      {
        question: "Is this made by Riot?",
        answer: "No. Independent open-source project, nothing to do with Riot.",
      },
    ],
  },
  {
    id: "not-showing",
    title: "Presence isn't showing",
    icon: EyeOff,
    entries: [
      {
        question: "League's own status shows instead",
        answer:
          `Your Riot account is probably linked to Discord, so Riot shows its own status too and the two keep swapping. To remove the link: ${DISCORD_UNLINK_STEPS.join(" ")} You'll lose Discord features inside the Riot and League clients, and you can link the two again whenever you like. Not linked and still seeing it? That's a bug.`,
        links: [{ label: "Ask on Discord", href: DISCORD_COMMUNITY_URL }],
      },
      {
        question: "Discord shows nothing at all",
        answer:
          "It only talks to Discord while League or Teamfight Tactics is running, so your status clears on purpose when you close the client. Check you're on the Discord desktop app too, the browser has no Rich Presence.",
      },
      {
        question: "Did I leave it paused?",
        answer:
          "Pause is on the Behavior page and it clears your status until you switch it back off. Worth a glance before assuming something's broken.",
      },
    ],
  },
  {
    id: "app",
    title: "Using the app",
    icon: AppWindow,
    entries: [
      {
        question: "I opened League RPC but League didn't start",
        answer:
          "It doesn't launch League, and that's deliberate: it's built to start with Windows, and nobody wants League opening the moment they boot. Start League however you normally do and League RPC picks it up, even mid-game.",
      },
      {
        question: "I closed the window and it's still running",
        answer:
          "On purpose. It hides to the tray so your presence keeps updating. Click the tray icon to bring the window back, right-click it for pause and quit, or make the X really mean quit under Behavior.",
      },
      {
        question: "Where are the logs?",
        answer:
          "Help page, Open logs folder. Copy diagnostics is faster and grabs everything I'd ask you for anyway.",
      },
      {
        question: "Can I change the images Discord shows?",
        answer:
          "Yes, under Discord images on the Display page, and on the TFT page for Teamfight Tactics. Use the League logo, or paste a link to your own image or GIF. It has to be a link because Discord doesn't take files from your PC. In game, the main image is still your champion or tactician.",
      },
      {
        question: "Can I change the app name Discord shows?",
        answer:
          "Advanced page for League, TFT page for Teamfight Tactics. Presets switch between the Discord applications this ships with, Custom takes your own App ID. The bold name comes from the application, the lines under it from Display.",
        links: [{ label: "Discord developer portal", href: DISCORD_DEVELOPER_PORTAL_URL }],
      },
    ],
  },
  {
    id: "game-data",
    title: "Game data",
    icon: Gamepad2,
    entries: [
      {
        question: "Does it support TFT, Arena, ARAM?",
        answer:
          "All of them. Rift, ARAM, Arena, TFT with Double Up and Hyper Roll, plus whatever mode is rotating this month.",
      },
      {
        question: "What does it show for the new TFT client?",
        answer:
          "Your tactician, queue, party size, rank, queue and match timers, and your health and placement as of the latest fight. Swap tacticians and your status follows. Level, stage and LP are gone because the new client doesn't share them. Everything TFT is on the TFT page.",
      },
      {
        question: "I have League and TFT open. Which one shows?",
        answer:
          "Whichever is further along: a game beats champ select or a queue, which beats a lobby, which beats sitting in the client. If both are idle, the one you opened last.",
      },
      {
        question: "Why does my CS jump instead of counting up?",
        answer: "Blame Riot's API. It only reports creep score in steps of ten, not per minion.",
      },
    ],
  },
];
