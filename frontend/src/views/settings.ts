// Settings workspace: grouped preferences with explicit reset. Changes are
// applied immediately and persisted by the SettingsStore (debounced).

import {
  AlgorithmPicker,
  button,
  checkbox,
  confirmDialog,
  kv,
  notice,
  panel,
  Segmented,
  select,
  textField,
  toast,
} from "../components";
import type { Settings } from "../api";
import type { Ctx, View } from "../context";
import { h, replace, show } from "../dom";
import { parseIntIn } from "../format";

const SCALES = [80, 90, 100, 110, 125, 150, 175, 200];

export function settingsView(ctx: Ctx): View {
  const store = ctx.settings;
  const body = h("div", { class: "settings" });
  const actionError = h("div", { class: "action-error" });
  show(actionError, false);

  function setActionError(msg: string): void {
    replace(
      actionError,
      msg
        ? notice("error", h("span", null, msg), " ", button("Dismiss", () => setActionError(""), { small: true, kind: "ghost" }))
        : null,
    );
    show(actionError, msg !== "");
  }

  function opts<T extends string>(items: [T, string][]): { value: T; label: string }[] {
    return items.map(([value, label]) => ({ value, label }));
  }

  function render(): void {
    const s = store.value;

    const theme = new Segmented<Settings["theme"]>(
      "Theme",
      opts([
        ["dark", "Dark"],
        ["light", "Light"],
        ["system", "System"],
      ]),
      s.theme,
      (v) => store.update((x) => void (x.theme = v)),
    );
    const scale = select(
      "UI scale",
      SCALES.map((n) => ({ value: String(n), label: `${n} %` })),
      String(s.uiScale),
      (v) => store.update((x) => void (x.uiScale = Number(v))),
    );
    const uiFont = select(
      "UI font",
      store.uiFonts.map((f) => ({ value: f, label: f })),
      s.uiFont,
      (v) => store.update((x) => void (x.uiFont = v)),
    );
    const digestFont = select(
      "Digest font",
      store.digestFonts.map((f) => ({ value: f, label: f })),
      s.digestFont,
      (v) => store.update((x) => void (x.digestFont = v)),
    );
    const motion = checkbox(
      "Reduce motion",
      s.reducedMotion,
      (v) => store.update((x) => void (x.reducedMotion = v)),
      "The operating system's reduced-motion preference is always respected.",
    );

    const hexCase = new Segmented<Settings["hexCase"]>(
      "Hex case",
      opts([
        ["lower", "lowercase"],
        ["upper", "UPPERCASE"],
      ]),
      s.hexCase,
      (v) => store.update((x) => void (x.hexCase = v)),
    );
    const outFmt = new Segmented<Settings["outputFormat"]>(
      "Output format",
      opts([
        ["hex", "Hex"],
        ["base64", "Base64"],
      ]),
      s.outputFormat,
      (v) => store.update((x) => void (x.outputFormat = v)),
    );
    const algErr = h("div", { class: "field-error", role: "alert" });
    show(algErr, false);
    const picker = new AlgorithmPicker(
      ctx.algorithms,
      s.defaultAlgorithms,
      (ids) => {
        if (ids.length === 0) {
          algErr.textContent = "Select at least one algorithm. The previous selection is kept.";
          show(algErr, true);
          return;
        }
        show(algErr, false);
        store.update((x) => void (x.defaultAlgorithms = ids));
      },
      { label: "Default algorithms" },
    );

    const live = checkbox("Live hashing", s.liveHash, (v) => store.update((x) => void (x.liveHash = v)));
    const debounce = textField(
      "Live-hash debounce (ms)",
      String(s.debounceMs),
      (v) => {
        const n = parseIntIn(v, 150, 250);
        if (n === null) {
          debounce.setError("Enter a whole number from 150 to 250.");
          return;
        }
        debounce.setError("");
        store.update((x) => void (x.debounceMs = n));
      },
      { inputmode: "numeric", width: "sm", hint: "150 to 250 ms" },
    );

    const workers = select(
      "Parallel files",
      [1, 2, 3, 4, 5, 6, 7, 8].map((n) => ({ value: String(n), label: String(n) })),
      String(s.workers),
      (v) => store.update((x) => void (x.workers = Number(v))),
    );
    const recursive = checkbox("Scan folders recursively by default", s.recursiveDefault, (v) =>
      store.update((x) => void (x.recursiveDefault = v)),
    );
    const hidden = checkbox("Exclude hidden and system files by default", s.excludeHidden, (v) =>
      store.update((x) => void (x.excludeHidden = v)),
    );

    const digestsBox = checkbox(
      "Store digest values",
      s.history.storeDigests,
      (v) => store.update((x) => void (x.history.storeDigests = v)),
      "Digests of low-entropy input can reveal that input.",
    );
    const namesBox = checkbox("Store file basenames", s.history.storeBasenames, (v) =>
      store.update((x) => void (x.history.storeBasenames = v)),
    );
    digestsBox.input.disabled = !s.history.enabled;
    namesBox.input.disabled = !s.history.enabled;
    const histOn = checkbox("Enable local history", s.history.enabled, (v) => {
      store.update((x) => void (x.history.enabled = v));
      digestsBox.input.disabled = !v;
      namesBox.input.disabled = !v;
    });
    const limit = textField(
      "History limit (entries)",
      String(s.history.limit),
      (v) => {
        const n = parseIntIn(v, 10, 10000);
        if (n === null) {
          limit.setError("Enter a whole number from 10 to 10000.");
          return;
        }
        limit.setError("");
        store.update((x) => void (x.history.limit = n));
      },
      { inputmode: "numeric", width: "sm", hint: "10 to 10000" },
    );

    const reset = button(
      "Reset to defaults",
      () => void doReset(),
      { kind: "danger", title: "Restore every preference to its default value" },
    );

    replace(
      body,
      panel("Appearance", theme.el, h("div", { class: "row" }, scale.el, uiFont.el, digestFont.el), motion.el),
      panel("Digests", h("div", { class: "row" }, hexCase.el, outFmt.el), picker.el, algErr),
      panel("Text hashing", live.el, debounce.el),
      panel("Files and folders", workers.el, recursive.el, hidden.el),
      panel(
        "History",
        notice(
          "warn",
          "History is stored locally as unencrypted JSON, and deleting entries is not secure erasure. " +
            "Digests of low-entropy input (short or guessable text) can reveal that input. " +
            "Raw text, absolute paths and expected digests are never stored.",
        ),
        histOn.el,
        digestsBox.el,
        namesBox.el,
        limit.el,
        kv([["Data folder", ctx.info.dataDir + (ctx.info.portable ? " (portable)" : "")]]),
      ),
      panel(
        "Clipboard",
        notice(
          "info",
          "Copied digests go to the operating system clipboard, which other applications and clipboard history may be able to read.",
        ),
      ),
      panel("Reset", h("p", { class: "muted" }, "Restores all preferences, including history options, to their defaults. Stored history entries are not deleted."), reset),
    );
  }

  async function doReset(): Promise<void> {
    const ok = await confirmDialog({
      title: "Reset all settings?",
      body: "Every preference will return to its default value.",
      confirm: "Reset",
      danger: true,
    });
    if (!ok) return;
    store.reset();
    await store.flush();
    render();
    if (store.lastError) {
      setActionError(`Settings could not be saved: ${store.lastError}`);
      toast("Settings could not be saved", "error");
    } else {
      setActionError("");
      toast("Settings reset to defaults", "ok");
    }
  }

  render();
  const el = h("div", { class: "settings-view" }, actionError, body);

  return {
    id: "settings",
    title: "Settings",
    purpose: "Appearance, defaults, local history and privacy options.",
    el,
    shown: () => {
      if (store.lastError) setActionError(`Last save failed: ${store.lastError}`);
    },
  };
}
