import { describe, expect, it } from "vitest";
import type { StatusSnapshot } from "../../bindings/github.com/its-haze/league-rpc/internal/app/models";
import { summarizeConnection } from "./connectionStatus";

function snapshot(over: Partial<StatusSnapshot> = {}): StatusSnapshot {
  return {
    league_process: true,
    lcu_connected: true,
    tft_process: false,
    tft_connected: false,
    lcu_stalled: false,
    discord_linked: false,
    discord_connected: true,
    paused: false,
    gameflow_phase: "None",
    presence: null,
    presence_cleared: false,
    ...over,
  };
}

describe("summarizeConnection", () => {
  it("reports connected when everything is up", () => {
    expect(summarizeConnection(snapshot())).toEqual({ label: "Connected", tone: "ok" });
  });

  it("shows a placeholder before the first snapshot lands", () => {
    expect(summarizeConnection(null).tone).toBe("idle");
  });

  it("puts pause ahead of every connection state", () => {
    const s = snapshot({ paused: true, league_process: false, discord_connected: false });
    expect(summarizeConnection(s).label).toBe("Paused");
  });

  it("treats no open game as idle, not a fault", () => {
    expect(summarizeConnection(snapshot({ league_process: false }))).toEqual({
      label: "No game open",
      tone: "idle",
    });
  });

  it("distinguishes a pending LCU from a missing Discord", () => {
    expect(summarizeConnection(snapshot({ lcu_connected: false })).label).toBe("Connecting");
    expect(summarizeConnection(snapshot({ discord_connected: false })).label).toBe("No Discord");
  });

  it("stops saying Connecting once the daemon reports a stall", () => {
    const s = snapshot({ lcu_connected: false, lcu_stalled: true });
    expect(summarizeConnection(s)).toEqual({ label: "Can't reach League", tone: "warn" });
  });

  it("treats TFT on its own as a running game", () => {
    const s = snapshot({ league_process: false, lcu_connected: false, tft_process: true });
    expect(summarizeConnection(s).label).toBe("Connecting");
    expect(summarizeConnection({ ...s, tft_connected: true }).label).toBe("Connected");
  });

  it("is connected through TFT while League is still starting", () => {
    const s = snapshot({ lcu_connected: false, tft_process: true, tft_connected: true });
    expect(summarizeConnection(s).label).toBe("Connected");
    expect(summarizeConnection({ ...s, lcu_stalled: true }).label).toBe("Can't reach League");
  });

  it("ignores a stale stall flag once the LCU connects", () => {
    expect(summarizeConnection(snapshot({ lcu_stalled: true })).label).toBe("Connected");
  });
});
