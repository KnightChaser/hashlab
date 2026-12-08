import { afterEach, describe, expect, it, vi } from "vitest";
import type { Settings, SettingsInfo } from "./api";
import { SettingsStore } from "./settings";

function makeInfo(): SettingsInfo {
  const defaults: Settings = {
    schemaVersion: 1,
    theme: "dark",
    uiScale: 100,
    uiFont: "Segoe UI",
    digestFont: "Cascadia Mono",
    hexCase: "lower",
    outputFormat: "hex",
    defaultAlgorithms: ["sha256", "sha512"],
    liveHash: true,
    debounceMs: 180,
    workers: 2,
    recursiveDefault: true,
    excludeHidden: false,
    reducedMotion: false,
    history: {
      enabled: false,
      limit: 500,
      storeDigests: false,
      storeBasenames: false,
    },
  };
  return {
    settings: structuredClone(defaults),
    defaults,
    uiFonts: ["Segoe UI"],
    digestFonts: ["Cascadia Mono"],
  };
}

describe("SettingsStore", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("applies theme, fonts, scale, and motion to the root element", () => {
    const root = document.createElement("div");
    const store = new SettingsStore(makeInfo(), async (s) => s);
    store.apply(root);

    expect(root.dataset.theme).toBe("dark");
    expect(root.dataset.motion).toBe("full");
    expect(root.style.getPropertyValue("--ui-scale")).toBe("1");

    store.update((s) => {
      s.theme = "light";
      s.reducedMotion = true;
      s.uiScale = 125;
    });
    store.apply(root);

    expect(root.dataset.theme).toBe("light");
    expect(root.dataset.motion).toBe("reduced");
    expect(root.style.getPropertyValue("--ui-scale")).toBe("1.25");
  });

  it("debounces saves and records lastError on flush failure", async () => {
    vi.useFakeTimers();
    const saver = vi.fn(async (s: Settings) => s);
    const store = new SettingsStore(makeInfo(), saver, 400);
    const changes: string[] = [];
    const off = store.onChange((s) => changes.push(s.theme));

    store.update((s) => {
      s.theme = "light";
    });
    store.update((s) => {
      s.hexCase = "upper";
    });
    expect(saver).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(400);
    expect(saver).toHaveBeenCalledTimes(1);
    expect(changes).toEqual(["light", "light"]);
    off();

    const failing = new SettingsStore(makeInfo(), async () => {
      throw new Error("disk full");
    });
    failing.reset();
    await failing.flush();
    expect(failing.lastError).toBe("disk full");
  });
});
