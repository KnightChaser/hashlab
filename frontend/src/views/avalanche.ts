// 05 Avalanche: single-bit flip / manual comparison and statistical batches.

import { api, errorText, type AvalancheSingle, type AvalancheSingleRequest, type BatchParams, type BatchResult, type Snapshot } from "../api";
import { algorithmSelect, button, chooseDialog, kv, notice, Segmented, textField, toast } from "../components";
import type { Ctx, View } from "../context";
import { bitAt, BitGrid, bitFrequency, histogram } from "../charts";
import { h, replace, show } from "../dom";
import { firstLoneSurrogate, groupInt, num, parseIntIn, percent } from "../format";
import { isTerminal } from "../jobs";
import { JobBar } from "../jobbar";

type Tab = "single" | "batch";

export function avalancheView(ctx: Ctx): View {
  let tab: Tab = "single";
  const sreq: AvalancheSingleRequest = { algorithm: "sha256", mode: "flip", inputA: "abc", formatA: "utf8", inputB: "abd", formatB: "utf8", byteIndex: 0, bitIndex: 0 };
  let last: AvalancheSingle | null = null;
  let picked = -1;
  let seq = 0;

  const tabSeg = new Segmented<Tab>(
    "Experiment",
    [
      { value: "single", label: "Single experiment" },
      { value: "batch", label: "Statistical batch" },
    ],
    tab,
    (v) => {
      tab = v;
      show(singleEl, v === "single");
      show(batchEl, v === "batch");
      actionBtn.textContent = v === "single" ? "Compare" : "Run batch";
    },
  );

  // ---------- single ----------
  const algSel = algorithmSelect(ctx.algorithms, "Algorithm", sreq.algorithm, (v) => {
    sreq.algorithm = v;
    schedule();
  });
  const modeSeg = new Segmented<AvalancheSingleRequest["mode"]>(
    "Mode",
    [
      { value: "flip", label: "Single-bit flip", title: "Flip exactly one bit of the original input" },
      { value: "manual", label: "Manual comparison", title: "Compare two independent byte strings" },
    ],
    sreq.mode,
    (v) => {
      sreq.mode = v;
      paintMode();
      schedule();
    },
  );
  const fmtA = fmtSeg("Original format", (v) => ((sreq.formatA = v), schedule()));
  const fmtB = fmtSeg("Comparison format", (v) => ((sreq.formatB = v), schedule()));
  const inA = h("textarea", { class: "editor editor-sm mono", spellcheck: "false", "aria-label": "Original input" });
  inA.value = sreq.inputA;
  const inB = h("textarea", { class: "editor editor-sm mono", spellcheck: "false", "aria-label": "Comparison input" });
  inB.value = sreq.inputB;
  inA.addEventListener("input", () => ((sreq.inputA = inA.value), schedule()));
  inB.addEventListener("input", () => ((sreq.inputB = inB.value), schedule()));
  const byteF = textField("Byte index", "0", (v) => {
    const n = parseIntIn(v, 0, 1 << 20);
    byteF.setError(n === null ? "Whole number ≥ 0" : "");
    if (n !== null) (sreq.byteIndex = n), schedule();
  }, { width: "s", inputmode: "numeric" });
  const bitF = textField("Bit index (0 = LSB)", "0", (v) => {
    const n = parseIntIn(v, 0, 7);
    bitF.setError(n === null ? "0–7" : "");
    if (n !== null) (sreq.bitIndex = n), schedule();
  }, { width: "s", inputmode: "numeric" });
  const flipBox = h("div", { class: "row gap wrap align-end" }, byteF.el, bitF.el, h("p", { class: "hint" }, "Bit 0 is the least significant bit, shown as the rightmost cell of its byte."));
  const bBox = h("div", { class: "stack-sm", hidden: true }, h("div", { class: "row gap" }, h("span", { class: "label" }, "COMPARISON"), fmtB.el), inB);
  const singleErr = h("div", { class: "field-error", role: "alert", hidden: true });
  const bytesOut = h("div", { class: "stack-sm" });
  const metrics = h("div");
  const gridA = new BitGrid({ kind: "value", label: "Original digest bits", onPick: pick });
  const gridB = new BitGrid({ kind: "value", label: "Changed digest bits", onPick: pick });
  const gridX = new BitGrid({ kind: "xor", label: "XOR mask (changed bits)", onPick: pick });
  const bitInfo = h("div", { class: "bit-info mono", "aria-live": "polite" }, "Click a cell to inspect a bit.");
  const singleNote = h("p", { class: "hint" });

  const singleEl = h(
    "div",
    { class: "stack" },
    h(
      "section",
      { class: "panel" },
      h("div", { class: "row gap wrap align-end" }, algSel.el, h("div", { class: "field" }, h("span", { class: "label" }, "Mode"), modeSeg.el)),
      h("div", { class: "split" }, h("div", { class: "stack-sm" }, h("div", { class: "row gap" }, h("span", { class: "label" }, "ORIGINAL"), fmtA.el), inA, flipBox), bBox),
      singleErr,
      bytesOut,
    ),
    h(
      "section",
      { class: "panel" },
      metrics,
      h(
        "div",
        { class: "grids" },
        h("div", { class: "grid-label" }, "A  original digest"),
        gridA.el,
        h("div", { class: "grid-label" }, "B  changed digest"),
        gridB.el,
        h("div", { class: "grid-label" }, "A XOR B"),
        gridX.el,
      ),
      h("div", { class: "legend" }, legend("bit-1", "1 (filled)"), legend("bit-0", "0 (outline)"), legend("xor-1", "changed"), legend("xor-0", "unchanged"), h("span", { class: "muted" }, "Cells run MSB → LSB within each byte, bytes left to right.")),
      bitInfo,
      singleNote,
      h("div", { class: "row gap" }, button("Export JSON…", () => void exportSingle(), { small: true })),
    ),
  );

  function fmtSeg(label: string, cb: (v: "utf8" | "hex") => void): Segmented<"utf8" | "hex"> {
    return new Segmented<"utf8" | "hex">(label, [
      { value: "utf8", label: "UTF-8" },
      { value: "hex", label: "Hex" },
    ], "utf8", cb);
  }

  function paintMode(): void {
    show(flipBox, sreq.mode === "flip");
    show(bBox, sreq.mode === "manual");
  }

  let timer: ReturnType<typeof setTimeout> | null = null;
  function schedule(): void {
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => void runSingle(), 150);
  }

  async function runSingle(): Promise<void> {
    for (const [v, f, name] of [[sreq.inputA, sreq.formatA, "Original"], [sreq.inputB, sreq.formatB, "Comparison"]] as const) {
      if (f === "utf8" && firstLoneSurrogate(v) >= 0) return singleError(`${name} contains an unpaired surrogate`);
    }
    const id = ++seq;
    try {
      const r = await api.avalancheSingle(sreq);
      if (id !== seq) return;
      if (!r.ok) return singleError(r.error);
      singleError("");
      last = r.result;
      paintSingle(r.result);
    } catch (e) {
      if (id === seq) singleError(errorText(e));
    }
  }

  function singleError(msg: string): void {
    singleErr.textContent = msg;
    show(singleErr, msg !== "");
    if (msg) metrics.classList.add("stale");
  }

  function paintSingle(r: AvalancheSingle): void {
    metrics.classList.remove("stale");
    const flip = sreq.mode === "flip";
    replace(
      bytesOut,
      hexLine("Original bytes", r.inputAHex, r.lenA),
      hexLine(flip ? "Mutated bytes" : "Comparison bytes", r.inputBHex, r.lenB),
      flip ? h("div", { class: "muted small mono" }, `byte ${sreq.byteIndex}: 0x${r.inputAHex.slice(sreq.byteIndex * 2, sreq.byteIndex * 2 + 2)} → 0x${r.inputBHex.slice(sreq.byteIndex * 2, sreq.byteIndex * 2 + 2)} (bit ${sreq.bitIndex} from LSB)`) : null,
    );
    replace(
      metrics,
      h(
        "div",
        { class: "counts" },
        count("Output length", `${r.digestBits} bits`),
        count("Hamming distance D", groupInt(r.distance)),
        count("Changed R = 100·D/n", percent(r.percent)),
        count("Ideal reference", "50 %"),
        count("Input distance", r.inputDistance < 0 ? "N/A (lengths differ)" : `${groupInt(r.inputDistance)} bit${r.inputDistance === 1 ? "" : "s"}`),
      ),
    );
    gridA.render(r.digestA);
    gridB.render(r.digestB);
    gridX.render(r.xor);
    singleNote.textContent = r.singleBitTrial
      ? "Single-bit avalanche trial. An individual trial is not expected to change exactly 50 % of the bits; see the batch tab for the distribution."
      : "General comparison: the inputs differ in more than one bit or in length, so this is not a one-bit avalanche experiment.";
    if (picked >= 0) pick(Math.min(picked, r.digestBits - 1));
  }

  function pick(k: number): void {
    if (!last) return;
    picked = k;
    [gridA, gridB, gridX].forEach((g) => g.select(k));
    const a = bitAt(last.digestA, k);
    const b = bitAt(last.digestB, k);
    bitInfo.textContent = `bit ${k} (byte ${Math.floor(k / 8)}, bit ${7 - (k % 8)} from LSB): A=${a}  B=${b}  XOR=${a ^ b}${a !== b ? "  changed" : "  unchanged"}`;
  }

  async function exportSingle(): Promise<void> {
    try {
      const p = await api.exportAvalancheSingle(sreq);
      if (p) toast(`Saved ${p}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  // ---------- batch ----------
  const breq: BatchParams = { algorithmId: "sha256", inputLen: 32, trials: 1000, seed: "", mode: "random" };
  let batchId = "";
  const bAlg = algorithmSelect(ctx.algorithms, "Algorithm", breq.algorithmId, (v) => (breq.algorithmId = v));
  const lenF = textField("Input length (bytes)", "32", (v) => {
    const n = parseIntIn(v, 1, 4096);
    lenF.setError(n === null ? "1–4096" : "");
    if (n !== null) breq.inputLen = n;
    paintTrials();
  }, { width: "s", inputmode: "numeric" });
  const trialsF = textField("Trials", "1000", (v) => {
    const n = parseIntIn(v, 1, 100000);
    trialsF.setError(n === null ? "1–100,000" : "");
    if (n !== null) breq.trials = n;
  }, { width: "s", inputmode: "numeric" });
  const seedF = textField("Seed", "", (v) => {
    breq.seed = v.trim();
    seedF.setError(v.trim() === "" || /^\d{1,20}$/.test(v.trim()) ? "" : "Decimal 0–18446744073709551615");
  }, { placeholder: "blank = random (reported)", mono: true, width: "m", inputmode: "numeric" });
  const bMode = new Segmented<BatchParams["mode"]>(
    "Batch mode",
    [
      { value: "random", label: "Random inputs", title: "Fresh random input and random bit position per trial" },
      { value: "fixed-base", label: "Fixed base", title: "Every single-bit flip of one random input" },
    ],
    breq.mode,
    (v) => {
      breq.mode = v;
      paintTrials();
    },
  );
  const fixedNote = h("p", { class: "hint", hidden: true });
  const bBar = new JobBar(ctx.jobs, { showBytes: false, unit: "trials" });
  const bOut = h("div", { class: "stack" });

  function paintTrials(): void {
    const fixed = breq.mode === "fixed-base";
    trialsF.input.disabled = fixed;
    show(fixedNote, fixed);
    fixedNote.textContent = `Fixed-base mode flips each of the ${groupInt(breq.inputLen * 8)} input bits of one random base input exactly once. These observations share a base input and are not independent; they are labelled separately from random-input results.`;
  }

  const batchEl = h(
    "div",
    { class: "stack", hidden: true },
    h(
      "section",
      { class: "panel" },
      h("div", { class: "row gap wrap align-end" }, bAlg.el, lenF.el, trialsF.el, seedF.el, h("div", { class: "field" }, h("span", { class: "label" }, "Mode"), bMode.el)),
      fixedNote,
      h("p", { class: "hint" }, "Inputs come from a documented deterministic PRNG (PCG, method hashlab-pcg-v1). It is for reproducible experiments only, never for secrets. The same seed and settings reproduce the histogram and metrics."),
    ),
    bBar.el,
    bOut,
  );

  async function runBatch(): Promise<void> {
    if (breq.seed && !/^\d{1,20}$/.test(breq.seed)) return toast("Seed must be a decimal integer", "error");
    try {
      const ref = await api.startAvalancheBatch(breq);
      batchId = ref.jobId;
      ctx.pin("avalanche", batchId);
      void ctx.prune();
      replace(bOut, h("p", { class: "muted" }, "Running…"));
      bBar.bind(batchId);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  bBar.onUpdate = (s: Snapshot) => {
    if (!isTerminal(s.state) || s.jobId !== batchId) return;
    void api.result<BatchResult>(batchId).then((r) => (r ? paintBatch(r) : replace(bOut, notice("error", s.error || "No result"))));
  };

  function paintBatch(r: BatchResult): void {
    const alg = ctx.alg(r.params.algorithmId);
    replace(
      bOut,
      r.partial ? notice("warn", `Partial result: cancelled after ${groupInt(r.completed)} of ${groupInt(r.requested)} trials. All metrics below use N = ${groupInt(r.completed)}.`) : null,
      r.params.mode === "fixed-base" ? notice("info", "Fixed-base experiment: all trials share one base input; observations are not independent.") : null,
      h(
        "section",
        { class: "panel" },
        h("h2", { class: "panel-title" }, `RESULT / ${alg?.name ?? r.params.algorithmId}`),
        h(
          "div",
          { class: "split" },
          kv([
            ["Trials completed (N)", `${groupInt(r.completed)} of ${groupInt(r.requested)}`],
            ["Mean distance", num(r.mean)],
            ["Sample SD (N−1)", r.sd === null ? "undefined (N = 1)" : num(r.sd)],
            ["Min / max", `${r.min} / ${r.max}`],
            ["Mean changed", percent(r.meanPercent, 3)],
          ]),
          kv([
            ["Ideal mean n/2", num(r.idealMean)],
            ["Ideal SD √n/2", num(r.idealSD)],
            ["Seed", h("span", { class: "mono" }, r.params.seed)],
            ["PRNG", h("span", { class: "mono" }, r.prngMethod)],
            ["Input length", `${groupInt(r.params.inputLen)} bytes`],
          ]),
        ),
        h("h3", { class: "sub" }, "Hamming distance histogram"),
        histogram(r.histogram, r.expected, r.idealMean, `Histogram of ${r.completed} distances with binomial reference`),
        h("div", { class: "legend" }, legend("bar", "observed count"), legend("ref-line", "expected N·P(Binomial(n, 0.5) = k)")),
        h("h3", { class: "sub" }, "Per-output-bit flip frequency"),
        bitFrequency(r.bitFlips, r.completed, "Flip frequency for each output bit"),
        h("p", { class: "muted small" }, `Descriptive only: mean absolute deviation from 0.5 = ${r.bitMeanAbsDeviation.toFixed(5)}; largest deviation ${r.bitMaxDeviation.toFixed(5)} at output bit ${r.bitMaxDeviationIndex} (MSB-first).`),
        notice("info", "The binomial curve is a theoretical model of independent, unbiased output bits. A mean near 50 % is an empirical observation; it does not prove the strict avalanche criterion, statistical independence or cryptographic security."),
        h("div", { class: "row gap" }, button("Export…", () => void exportBatch(), { small: true })),
      ),
    );
  }

  async function exportBatch(): Promise<void> {
    const f = await chooseDialog("Export batch", h("p", null, "Exports include seed, PRNG method, parameters, histogram and metrics."), [
      { value: "csv", label: "CSV" },
      { value: "json", label: "JSON", kind: "primary" },
    ]);
    if (!f) return;
    try {
      const p = await api.exportResults({ jobId: batchId, format: f, raw: false, onlyFailures: false });
      if (p) toast(`Saved ${p}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  const actionBtn = button("Compare", () => (tab === "single" ? void runSingle() : void runBatch()), { kind: "primary", kbd: "Ctrl+Enter" });
  paintMode();
  paintTrials();
  queueMicrotask(() => void runSingle());

  return {
    id: "avalanche",
    title: "Avalanche laboratory",
    purpose: "Observe how small input changes propagate to digest bits, one trial at a time or as a reproducible batch.",
    el: h("div", { class: "stack" }, h("div", { class: "row" }, tabSeg.el), singleEl, batchEl),
    actions: actionBtn,
    run: () => actionBtn.click(),
    focus: () => inA.focus(),
  };
}

function hexLine(label: string, hex: string, len: number): HTMLElement {
  const shown = hex.length > 256 ? hex.slice(0, 256) + "…" : hex;
  return h("div", { class: "hexline" }, h("span", { class: "label" }, `${label} (${groupInt(len)} B)`), h("span", { class: "mono", title: hex.length > 256 ? "Truncated for display" : "" }, shown.replace(/(..)/g, "$1 ").trim() || "(empty)"));
}

function count(k: string, v: string): HTMLElement {
  return h("div", { class: "count" }, h("div", { class: "count-k" }, k), h("div", { class: "count-v mono" }, v));
}

function legend(cls: string, text: string): HTMLElement {
  return h("span", { class: "legend-item" }, h("span", { class: `swatch swatch-${cls}`, "aria-hidden": "true" }), text);
}
