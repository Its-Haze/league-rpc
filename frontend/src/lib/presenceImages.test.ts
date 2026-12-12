import { describe, expect, it } from "vitest";
import { LEAGUE_IMAGES, TFT_IMAGES, tileConfig } from "./presenceImages";
import { DefaultConfig } from "./testFixtures";

describe.each([
  ["League", LEAGUE_IMAGES],
  ["TFT", TFT_IMAGES],
])("%s images", (_, images) => {
  it.each(["main", "badge"] as const)("offers the default %s choice first", (name) => {
    const slot = images[name];
    expect(slot.options[0].source).toBe(slot.get(DefaultConfig()).source);
  });

  it("changes one slot and leaves the other alone", () => {
    const cfg = DefaultConfig();
    const own = { source: "custom", url: "https://example.com/cat.gif" };
    const next = { ...cfg, ...images.badge.set(cfg, own) };
    expect(images.badge.get(next)).toEqual(own);
    expect(images.main.get(next)).toEqual(images.main.get(cfg));
  });
});

describe("badge note", () => {
  it("only warns when the rank emblem covers a badge the user picked", () => {
    const cfg = DefaultConfig();
    const note = LEAGUE_IMAGES.badge.note!;
    expect(note(cfg)).toBe("");
    cfg.display.badge = { source: "hidden", url: "" };
    expect(note(cfg)).not.toBe("");
    cfg.display.default.show_rank = false;
    expect(note(cfg)).toBe("");
  });
});

describe("tileConfig", () => {
  it("picks the source, keeps the link, and turns rank off for both games", () => {
    const cfg = DefaultConfig();
    cfg.display.badge = { source: "auto", url: "https://example.com/cat.gif" };
    const tile = tileConfig(cfg, LEAGUE_IMAGES.badge, "custom");
    expect(tile.display.badge).toEqual({ source: "custom", url: "https://example.com/cat.gif" });
    expect(tile.display.default.show_rank).toBe(false);
    expect(tile.tft.show_rank).toBe(false);
    expect(cfg.display.default.show_rank).toBe(true);
  });
});
