// 01 Text: live hashing of UTF-8, hex or Base64 input.

import { api, clipboardGet, errorText, type TextHashRequest, type TextHashResult } from "../api";
import {
  AlgorithmPicker,
  button,
  checkbox,
  chooseDialog,
  copyText,
  DigestCard,
  digestsAsText,
  Segmented,
  select,
  toast,
} from "../components";
import type { Ctx, View } from "../context";
import { h, replace, show } from "../dom";
import { firstLoneSurrogate, groupInt, type DigestView } from "../format";
import { LatestRequest } from "../live";

type Fmt = TextHashRequest["format"];
type LE = TextHashRequest["lineEnding"];

/** Client-side guard before crossing the bridge: far above the 1 MiB byte
 * limit, so the backend remains the authority on exact size. */
const MAX_CHARS = 4 * 1024 * 1024;

export function textView(ctx: Ctx): View {
  const st = ctx.settings.value;
  let algs = [...st.defaultAlgorithms];
  let fmt: Fmt = "utf8";
  let le: LE = "asis";
  let live = st.liveHash;
  let view: DigestView = st.outputFormat === "base64" ? "base64" : st.hexCase;
  let last: TextHashResult | null = null;
  let cards: DigestCard[] = [];

  const input = h("textarea", {
    class: "editor mono",
    spellcheck: "false",
    autocomplete: "off",
    "aria-label": "Input",
    placeholder: "Type or paste input. Nothing is trimmed or normalized.",
  });
  const inputLabel = h("span", null, "INPUT / UTF-8");
  const stats = h("div", { class: "stats mono", "aria-live": "off" });
  const inputErr = h("div", { class: "field-error", role: "alert", hidden: true });
  const tooLarge = h(
    "div",
    { class: "notice notice-warn", hidden: true },
    "Input exceeds the 1 MiB interactive limit. Nothing was truncated. ",
    button("Open Files workspace", () => ctx.navigate("files"), { small: true }),
  );
  const results = h("div", { class: "digests", "aria-live": "polite" });
  const resultState = h("span", { class: "muted" });
  const resultLabel = h("span", null, "DIGESTS / HEX");

  const runner = new LatestRequest<TextHashRequest, TextHashResult>(
    (req, id) => api.hashText({ ...req, requestId: id }),
    {
      onPending: () => markStale(true),
      onResult: (r) => paint(r),
      onError: (e) => fail(errorText(e)),
    },
    st.debounceMs,
  );

  const fmtSeg = new Segmented<Fmt>(
    "Input format",
    [
      { value: "utf8", label: "UTF-8", title: "Text encoded as UTF-8 without BOM" },
      { value: "hex", label: "Hex", title: "Hexadecimal byte pairs; whitespace allowed between pairs" },
      { value: "base64", label: "Base64", title: "Standard padded Base64" },
    ],
    fmt,
    (v) => {
      fmt = v;
      inputLabel.textContent = `INPUT / ${v === "utf8" ? "UTF-8" : v.toUpperCase()}`;
      leSel.input.disabled = v !== "utf8";
      changed();
    },
  );
  const leSel = select<LE>(
    "Line breaks",
    [
      { value: "asis", label: "As received (LF from editor)" },
      { value: "lf", label: "Convert to LF" },
      { value: "crlf", label: "Convert to CRLF" },
    ],
    le,
    (v) => {
      le = v;
      changed();
    },
  );
  const viewSeg = new Segmented<DigestView>(
    "Digest format",
    [
      { value: "lower", label: "hex" },
      { value: "upper", label: "HEX" },
      { value: "base64", label: "Base64" },
    ],
    view,
    (v) => {
      view = v;
      resultLabel.textContent = `DIGESTS / ${v === "base64" ? "BASE64" : "HEX"}`;
      cards.forEach((c) => c.setView(v));
    },
  );
  resultLabel.textContent = `DIGESTS / ${view === "base64" ? "BASE64" : "HEX"}`;

  const liveBox = checkbox("Live", live, (v) => {
    live = v;
    if (v) changed();
  }, "Recompute automatically while typing");
  const calcBtn = button("Calculate", () => calculate(), { kind: "primary", kbd: "Ctrl+Enter" });
  const picker = new AlgorithmPicker(ctx.algorithms, algs, (ids) => {
    algs = ids;
    changed();
  });

  const copyAllBtn = button("Copy all", () => last && void copyText(digestsAsText(last.digests, view), "all digests"), { small: true, title: "Copy labelled digests as text" });
  const copyJsonBtn = button("Copy JSON", () => last && void copyText(jsonOf(last), "digests as JSON"), { small: true });
  const exportBtn = button("Export…", () => void exportDigests(), { small: true, title: "Save digests through a native save dialog" });

  function request(): TextHashRequest {
    return { requestId: 0, input: input.value, format: fmt, lineEnding: le, algorithms: algs };
  }

  function validate(): string {
    const v = input.value;
    if (v.length > MAX_CHARS) return "too-large";
    if (fmt === "utf8") {
      const i = firstLoneSurrogate(v);
      if (i >= 0) return `Input contains an unpaired UTF-16 surrogate at position ${i + 1}; it cannot be encoded as UTF-8. Remove it or use Hex input.`;
    }
    if (algs.length === 0) return "Select at least one algorithm.";
    return "";
  }

  function changed(): void {
    runner.delayMs = ctx.settings.value.debounceMs;
    if (!live) {
      markStale(last !== null);
      return;
    }
    const err = validate();
    if (err) return reject(err);
    runner.schedule(request());
  }

  function calculate(): void {
    const err = validate();
    if (err) return reject(err);
    runner.now(request());
  }

  function reject(err: string): void {
    runner.cancel();
    if (err === "too-large") {
      showTooLarge(true);
      setErr("");
    } else {
      showTooLarge(false);
      setErr(err);
    }
    markStale(last !== null);
    resultState.textContent = "Not computed";
  }

  function setErr(msg: string): void {
    inputErr.textContent = msg;
    show(inputErr, msg !== "");
    input.setAttribute("aria-invalid", String(msg !== ""));
  }

  function showTooLarge(v: boolean): void {
    show(tooLarge, v);
  }

  function markStale(stale: boolean): void {
    cards.forEach((c) => c.setStale(stale));
    copyAllBtn.disabled = copyJsonBtn.disabled = exportBtn.disabled = stale || !last;
    results.classList.toggle("stale", stale);
    resultState.textContent = stale ? (live ? "Updating…" : "Out of date — press Calculate") : "";
  }

  function paint(r: TextHashResult): void {
    if (!r.ok) {
      showTooLarge(r.tooLarge);
      setErr(r.tooLarge ? "" : r.error);
      resultState.textContent = "Not computed";
      markStale(last !== null);
      if (last === null) replace(results, h("p", { class: "muted" }, "No digest: fix the input above."));
      replace(stats, "—");
      return;
    }
    showTooLarge(false);
    setErr("");
    last = r;
    cards = r.digests.map((d) => new DigestCard(d, view, ctx.alg(d.algorithmId)?.legacy ?? false));
    replace(results, cards.length ? cards.map((c) => c.el) : h("p", { class: "muted" }, "Select an algorithm."));
    replace(
      stats,
      statItem("Bytes", groupInt(r.bytes)),
      statItem("Bits", groupInt(r.bits)),
      r.codePoints >= 0 ? statItem("Code points", groupInt(r.codePoints)) : null,
      r.lines >= 0 ? statItem("Lines", groupInt(r.lines)) : null,
      statItem("Encoding", r.encoding),
    );
    markStale(false);
    resultState.textContent = `${(r.elapsedUs / 1000).toFixed(2)} ms`;
  }

  function fail(msg: string): void {
    setErr(msg);
    markStale(last !== null);
  }

  async function exportDigests(): Promise<void> {
    if (!last) return;
    const f = await chooseDialog(
      "Export digests",
      h("p", null, "Save as labelled plain text or as JSON (with byte count and encoding). The input itself is never exported."),
      [
        { value: "txt", label: "Plain text" },
        { value: "json", label: "JSON", kind: "primary" },
      ],
    );
    if (f === null) return;
    try {
      const p = await api.exportTextDigests(request(), f, view === "upper", view === "base64");
      if (p) toast(`Saved ${p}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  input.addEventListener("input", () => changed());

  const pasteBtn = button("Paste", async () => {
    try {
      const t = await clipboardGet();
      const s0 = input.selectionStart ?? input.value.length;
      const s1 = input.selectionEnd ?? s0;
      input.setRangeText(t, s0, s1, "end");
      input.focus();
      changed();
    } catch (e) {
      toast(`Paste failed: ${errorText(e)}`, "error");
    }
  }, { small: true, title: "Insert clipboard text (user initiated)" });
  const clearBtn = button("Clear", () => {
    input.value = "";
    input.focus();
    changed();
  }, { small: true });

  const el = h(
    "div",
    { class: "text-view" },
    h(
      "div",
      { class: "split" },
      h(
        "section",
        { class: "panel pane" },
        h("div", { class: "panel-bar" }, h("h2", { class: "panel-title" }, inputLabel), h("span", { class: "grow" }), pasteBtn, clearBtn),
        h("div", { class: "row wrap gap" }, fmtSeg.el, leSel.el),
        input,
        inputErr,
        tooLarge,
        stats,
        h("p", { class: "hint" }, "The editor delivers line breaks as LF. Use the conversion option or Hex input when exact CR/CRLF bytes matter."),
      ),
      h(
        "section",
        { class: "panel pane" },
        h("div", { class: "panel-bar" }, h("h2", { class: "panel-title" }, resultLabel), resultState, h("span", { class: "grow" }), viewSeg.el),
        results,
        h("div", { class: "row gap" }, copyAllBtn, copyJsonBtn, exportBtn),
      ),
    ),
    h("section", { class: "panel" }, picker.el),
  );

  replace(results, h("p", { class: "muted" }, "Computing…"));
  markStale(false);
  queueMicrotask(() => runner.now(request()));

  ctx.settings.onChange((s) => {
    runner.delayMs = s.debounceMs;
  });

  return {
    id: "text",
    title: "Text hashing",
    purpose: "Hash the exact bytes of typed, hex or Base64 input. Input stays in memory and is never stored.",
    el,
    actions: h("div", { class: "row gap" }, liveBox.el, calcBtn),
    focus: () => input.focus(),
    run: () => calculate(),
    shown: () => input.focus(),
  };
}

function statItem(k: string, v: string): HTMLElement {
  return h("span", { class: "stat" }, h("span", { class: "stat-k" }, k), h("span", { class: "stat-v" }, v));
}

function jsonOf(r: TextHashResult): string {
  return (
    JSON.stringify(
      {
        bytes: r.bytes,
        encoding: r.encoding,
        digests: r.digests.map((d) => ({ algorithm: d.algorithmId, bits: d.bits, hex: d.hex, base64: d.base64 })),
      },
      null,
      2,
    ) + "\n"
  );
}
