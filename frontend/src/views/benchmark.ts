// 06 Benchmark: in-memory streaming, short-message latency and file runs.

import { api, errorText, type BenchmarkRequest, type BenchResult, type BenchSummary, type DropEvent, type Snapshot } from "../api";
import { AlgorithmPicker, button, checkbox, chooseDialog, kv, notice, Segmented, select, textField, toast } from "../components";
import type { Ctx, View } from "../context";
import { rankedBars } from "../charts";
import { h, replace, show } from "../dom";
import { bytesFull, duration, gbits, groupInt, nsPerOp, parseFloatIn, parseIntIn, perSecond, rate, type RateUnit } from "../format";
import { isTerminal } from "../jobs";
import { JobBar } from "../jobbar";

type Mode = BenchmarkRequest["mode"];

export function benchmarkView(ctx: Ctx): View {
  const req: BenchmarkRequest = {
    mode: "streaming",
    algorithms: ["sha256", "sha512", "blake3-256"].filter((id) => ctx.alg(id)),
    blockSize: 1 << 20,
    messageSize: 64,
    durationSec: 1,
    repeats: 5,
    combined: false,
    filePath: "",
  };
  let unit: RateUnit = "MiB/s";
  let jobId = "";
  let result: BenchResult | null = null;

  const modeSeg = new Segmented<Mode>(
    "Benchmark mode",
    [
      { value: "streaming", label: "Streaming throughput", title: "Repeated Write of one buffer into a fresh hasher per trial" },
      { value: "latency", label: "Short-message latency", title: "New hasher, Write and Sum per message" },
      { value: "file", label: "File end-to-end", title: "Open, read and hash a real file" },
    ],
    req.mode,
    (v) => {
      req.mode = v;
      paint();
    },
  );
  const picker = new AlgorithmPicker(ctx.algorithms, req.algorithms, (ids) => (req.algorithms = ids));
  const blockSel = select<string>(
    "Block size",
    [
      { value: String(4 << 10), label: "4 KiB" },
      { value: String(64 << 10), label: "64 KiB" },
      { value: String(1 << 20), label: "1 MiB" },
      { value: String(16 << 20), label: "16 MiB" },
    ],
    String(req.blockSize),
    (v) => (req.blockSize = Number(v)),
  );
  const msgSel = select<string>(
    "Message size",
    [16, 64, 256, 1024, 4096].map((n) => ({ value: String(n), label: `${n} B` })),
    String(req.messageSize),
    (v) => (req.messageSize = Number(v)),
  );
  const durF = textField("Trial duration (s)", "1", (v) => {
    const n = parseFloatIn(v, 0.25, 10);
    durF.setError(n === null ? "0.25–10" : "");
    if (n !== null) req.durationSec = n;
  }, { width: "s", inputmode: "decimal" });
  const repF = textField("Repeats", "5", (v) => {
    const n = parseIntIn(v, 1, 10);
    repF.setError(n === null ? "1–10" : "");
    if (n !== null) req.repeats = n;
  }, { width: "s", inputmode: "numeric" });
  const filePathEl = h("div", { class: "path mono" }, "No file selected");
  const fileBtn = button("Choose file…", () => void pickFile(), { small: true, kbd: "Ctrl+O" });
  const combined = checkbox("All algorithms in one pass (combined)", req.combined, (v) => (req.combined = v), "Counts physical bytes once; reports effective throughput of the combined work");
  const fileBox = h(
    "div",
    { class: "stack-sm", hidden: true },
    h("div", { class: "row gap align-end" }, h("div", { class: "field grow" }, h("span", { class: "label" }, "File"), filePathEl), fileBtn),
    combined.el,
    h("p", { class: "hint" }, "Read-only. Repeats are influenced by the OS page cache; HashLab does not flush caches, so results are not raw disk speed."),
  );
  const semNote = h("p", { class: "hint" });

  const unitSeg = new Segmented<RateUnit>("Throughput unit", [
    { value: "MiB/s", label: "MiB/s" },
    { value: "MB/s", label: "MB/s" },
  ], unit, (v) => {
    unit = v;
    if (result) paintResult(result);
  });

  const bar = new JobBar(ctx.jobs, { showBytes: false, unit: "steps" });
  const out = h("div", { class: "stack" });
  const runBtn = button("Run benchmark", () => void run(), { kind: "primary", kbd: "Ctrl+Enter" });

  function paint(): void {
    show(blockSel.el, req.mode === "streaming");
    show(msgSel.el, req.mode === "latency");
    show(fileBox, req.mode === "file");
    durF.input.disabled = req.mode === "file";
    semNote.textContent =
      req.mode === "streaming"
        ? "Streaming: one preallocated buffer is written repeatedly into a fresh hasher per trial until the duration elapses, then finalized. Warm-up (250 ms per algorithm) is not reported; algorithm order rotates each repeat."
        : req.mode === "latency"
          ? "Latency: every operation creates a hasher, writes one message and computes the digest. Hashes per second here are not comparable to streaming throughput."
          : "File: elapsed time runs from opening the file to the final digest, including metadata checks. Each repeat reads the whole file.";
  }

  async function pickFile(): Promise<void> {
    try {
      const p = await api.selectFile("Choose a file to benchmark");
      if (p) setFile(p);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  function setFile(p: string): void {
    req.filePath = p;
    filePathEl.textContent = p;
    filePathEl.title = p;
  }

  async function run(): Promise<void> {
    if (req.algorithms.length === 0) return toast("Select at least one algorithm", "error");
    if (req.mode === "file" && !req.filePath) return toast("Choose a file first", "error");
    if (ctx.jobs.activeHeavy()) return toast("Another heavy job is running; benchmarks run alone", "error");
    try {
      const ref = await api.startBenchmark(req);
      jobId = ref.jobId;
      ctx.pin("benchmark", jobId);
      void ctx.prune();
      result = null;
      replace(out, h("p", { class: "muted" }, "Measuring… keep other heavy work closed for more stable numbers."));
      bar.bind(jobId);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  bar.onUpdate = (s: Snapshot) => {
    if (!isTerminal(s.state) || s.jobId !== jobId) return;
    void api.result<BenchResult>(jobId).then((r) => {
      if (!r) return replace(out, notice(s.state === "cancelled" ? "warn" : "error", s.state === "cancelled" ? "Cancelled before any sample completed." : s.error || "No result"));
      result = r;
      paintResult(r);
    });
  };

  function metricText(m: BenchSummary, v: number): string {
    return m.metric === "ns_per_op" ? nsPerOp(v) : rate(v, unit);
  }

  function paintResult(r: BenchResult): void {
    const p = r.params;
    const latency = p.mode === "latency";
    const scale = (v: number) => (latency ? v : unit === "MiB/s" ? v / 1048576 : v / 1e6);
    const data = r.summaries.map((m) => ({
      label: m.name,
      value: scale(m.median),
      min: scale(m.min),
      max: scale(m.max),
      samples: r.samples.filter((x) => x.algorithmId === m.algorithmId).map((x) => scale(latency ? x.nsPerOp : x.bytesPerSec)),
      text: metricText(m, m.median),
    }));
    const modeName = p.mode === "streaming" ? `Streaming, ${bytesFull(p.blockSize)} blocks` : latency ? `Latency, ${p.messageSize}-byte messages` : `File ${p.fileName}${p.combined ? " (combined pass)" : ""}`;
    replace(
      out,
      r.partial ? notice("warn", "Partial result: the run was cancelled. Only completed samples are shown.") : null,
      h(
        "section",
        { class: "panel" },
        h("div", { class: "panel-bar" }, h("h2", { class: "panel-title" }, `RANKING / ${modeName.toUpperCase()}`), h("span", { class: "grow" }), latency ? null : unitSeg.el),
        h("p", { class: "muted small" }, latency ? "Median ns per operation (lower is faster). Bars: median; line: min–max; dots: repeats." : `Median throughput in ${unit} (${unit === "MiB/s" ? "2^20" : "10^6"} bytes/s). Bars: median; line: min–max; dots: repeats.`),
        data.length ? rankedBars(data, !latency, latency ? "ns/op (median)" : `${unit} (median)`) : h("p", { class: "muted" }, "No samples."),
        h("div", { class: "table-scroll" }, summaryTable(r, latency)),
      ),
      h(
        "details",
        { class: "disclosure panel" },
        h("summary", null, `Raw samples (${groupInt(r.samples.length)})`),
        h("div", { class: "table-scroll" }, samplesTable(r)),
        h("p", { class: "hint" }, "Algorithm order per repeat: " + r.orders.map((o, i) => `#${i + 1} ${o.join(" → ")}`).join("; ")),
      ),
      h(
        "section",
        { class: "panel" },
        h("h2", { class: "panel-title" }, "HOST"),
        kv([
          ["CPU", `${r.host.cpu}${r.host.cpuSource ? " (" + r.host.cpuSource + ")" : ""}`],
          ["OS / architecture", `${r.host.os} / ${r.host.arch}`],
          ["Logical CPUs", String(r.host.logicalCpus)],
          ["Go / build", `${r.host.goVersion} / ${r.host.buildMode}`],
          ["Workers", String(r.host.workers)],
          ["Libraries", Object.entries(r.host.libraries ?? {}).map(([k, v]) => `${k} ${v}`).join(", ")],
          ["Parameters", `${p.repeats} repeats${p.mode === "file" ? "" : `, ${p.durationSec} s per trial`}${r.fileSize !== undefined ? ", file " + bytesFull(r.fileSize) : ""}`],
          ["Started", r.startedAt],
        ]),
        (r.host.notes ?? []).map((n) => h("p", { class: "hint" }, n)),
        h("p", { class: "hint" }, "Results describe this implementation on this host right now. CPU acceleration, power and thermal state, caches and other workloads affect them; they are not universal rankings."),
        h("div", { class: "row gap" }, button("Export…", () => void exportRun(), { small: true })),
      ),
    );
  }

  function summaryTable(r: BenchResult, latency: boolean): HTMLTableElement {
    return h(
      "table",
      { class: "grid", "aria-label": "Summary" },
      h("thead", null, h("tr", null, ["Algorithm", "Samples", "Median", "Min", "Max", "Mean", "SD", latency ? "Hashes/s" : "Gbit/s"].map((c) => h("th", { scope: "col" }, c)))),
      h(
        "tbody",
        null,
        r.summaries.map((m) =>
          h(
            "tr",
            null,
            h("td", null, m.name),
            h("td", { class: "num" }, String(m.samples)),
            h("td", { class: "num" }, metricText(m, m.median)),
            h("td", { class: "num" }, metricText(m, m.min)),
            h("td", { class: "num" }, metricText(m, m.max)),
            h("td", { class: "num" }, metricText(m, m.mean)),
            h("td", { class: "num" }, metricText(m, m.sd)),
            h("td", { class: "num" }, latency ? perSecond(m.hashesPerSec ?? 0) : gbits(m.median)),
          ),
        ),
      ),
    );
  }

  function samplesTable(r: BenchResult): HTMLTableElement {
    const latency = r.params.mode === "latency";
    return h(
      "table",
      { class: "grid", "aria-label": "Raw samples" },
      h("thead", null, h("tr", null, ["Algorithm", "Repeat", "Position", "Bytes", "Ops", "Elapsed", latency ? "ns/op" : "Throughput", r.params.mode === "file" ? "Digest" : null].filter(Boolean).map((c) => h("th", { scope: "col" }, c as string)))),
      h(
        "tbody",
        null,
        r.samples.map((x) =>
          h(
            "tr",
            null,
            h("td", null, ctx.alg(x.algorithmId)?.name ?? x.algorithmId),
            h("td", { class: "num" }, String(x.repeat)),
            h("td", { class: "num" }, String(x.position)),
            h("td", { class: "num" }, groupInt(x.bytes)),
            h("td", { class: "num" }, groupInt(x.ops)),
            h("td", { class: "num" }, duration(x.elapsedNs / 1e6)),
            h("td", { class: "num" }, latency ? nsPerOp(x.nsPerOp) : rate(x.bytesPerSec, unit)),
            r.params.mode === "file" ? h("td", { class: "mono small" }, x.digest ?? "") : null,
          ),
        ),
      ),
    );
  }

  async function exportRun(): Promise<void> {
    const f = await chooseDialog("Export benchmark", h("p", null, "Exports include all run options, host details and raw samples. Absolute file paths are omitted."), [
      { value: "csv", label: "CSV" },
      { value: "json", label: "JSON", kind: "primary" },
    ]);
    if (!f) return;
    try {
      const p = await api.exportResults({ jobId, format: f, raw: false, onlyFailures: false });
      if (p) toast(`Saved ${p}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  paint();

  return {
    id: "benchmark",
    title: "Benchmark",
    purpose: "Measure the real implementations on this computer. Streaming, latency and file modes use different semantics and are never shown on one axis.",
    el: h(
      "div",
      { class: "stack" },
      h(
        "section",
        { class: "panel" },
        h("div", { class: "row" }, modeSeg.el),
        h("div", { class: "row gap wrap align-end" }, blockSel.el, msgSel.el, durF.el, repF.el),
        fileBox,
        semNote,
        picker.el,
      ),
      bar.el,
      out,
    ),
    actions: runBtn,
    run: () => void run(),
    open: () => void (req.mode === "file" ? pickFile() : undefined),
    drop: (ev: DropEvent) => {
      const f = ev.files[0];
      if (!f) return;
      req.mode = "file";
      modeSeg.set("file");
      paint();
      setFile(f);
    },
  };
}
