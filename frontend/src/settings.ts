// Settings store: applies preferences to the document and persists them
// through the backend with a short debounce (no write per keystroke).

import type { Settings, SettingsInfo } from "./api";

export type Saver = (s: Settings) => Promise<Settings>;

export class SettingsStore {
  private s: Settings;
  private listeners = new Set<(s: Settings) => void>();
  private timer: ReturnType<typeof setTimeout> | null = null;
  private mq: MediaQueryList | null = null;
  readonly defaults: Settings;
  readonly uiFonts: string[];
  readonly digestFonts: string[];
  lastError = "";

  constructor(
    info: SettingsInfo,
    private readonly saver: Saver,
    private readonly saveDelayMs = 400,
  ) {
    this.s = structuredClone(info.settings);
    this.defaults = structuredClone(info.defaults);
    this.uiFonts = info.uiFonts;
    this.digestFonts = info.digestFonts;
    if (typeof window.matchMedia === "function") {
      this.mq = window.matchMedia("(prefers-color-scheme: dark)");
      this.mq.addEventListener?.("change", () => this.apply());
    }
  }

  get value(): Settings {
    return this.s;
  }

  onChange(cb: (s: Settings) => void): () => void {
    this.listeners.add(cb);
    return () => this.listeners.delete(cb);
  }

  update(patch: (s: Settings) => void): void {
    const next = structuredClone(this.s);
    patch(next);
    this.s = next;
    this.apply();
    this.listeners.forEach((l) => l(this.s));
    this.scheduleSave();
  }

  reset(): void {
    this.update((s) => Object.assign(s, structuredClone(this.defaults)));
  }

  resolvedTheme(): "dark" | "light" {
    if (this.s.theme === "system") return this.mq && !this.mq.matches ? "light" : "dark";
    return this.s.theme;
  }

  reducedMotion(): boolean {
    if (this.s.reducedMotion) return true;
    return typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  }

  /** Applies theme, fonts, scale and motion to the document. */
  apply(root: HTMLElement = document.documentElement): void {
    root.dataset.theme = this.resolvedTheme();
    root.dataset.motion = this.reducedMotion() ? "reduced" : "full";
    root.style.setProperty("--font-ui", `"${this.s.uiFont}", "Segoe UI", system-ui, sans-serif`);
    root.style.setProperty("--font-mono", `"${this.s.digestFont}", "Cascadia Mono", Consolas, monospace`);
    root.style.setProperty("--ui-scale", String(this.s.uiScale / 100));
    root.style.fontSize = `${(14.5 * this.s.uiScale) / 100}px`;
  }

  /** Persists immediately (used on reset and before quitting). */
  async flush(): Promise<void> {
    if (this.timer !== null) {
      clearTimeout(this.timer);
      this.timer = null;
    }
    try {
      const saved = await this.saver(this.s);
      this.lastError = "";
      if (JSON.stringify(saved) !== JSON.stringify(this.s)) {
        this.s = saved;
        this.apply();
        this.listeners.forEach((l) => l(this.s));
      }
    } catch (e) {
      this.lastError = typeof e === "string" ? e : e instanceof Error ? e.message : String(e);
    }
  }

  private scheduleSave(): void {
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = setTimeout(() => {
      this.timer = null;
      void this.flush();
    }, this.saveDelayMs);
  }
}
