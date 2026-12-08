// 04 Verify: expected digest vs. text/file, and sidecar/manifest verification.

import { api, errorText, type CompareResult, type DropEvent, type ManifestInfo, type Snapshot, type TextHashRequest, type VerifyResult, type VerifyRow } from "../api";
import {
  algorithmSelect,
  button,
  checkbox,
  chooseDialog,
  copyText,
  empty,
  notice,
  PagedTable,
  Segmented,
  select,
  statusTag,
  textField,
  toast,
  type Column,
} from "../components";
import type { Ctx, View } from "../context";
import { h, replace, show } from "../dom";
import { bytesShort, firstLoneSurrogate, groupInt, plural } from "../format";
import { isTerminal } from "../jobs";
import { JobBar } from "../jobbar";

type Mode = "digest" | "manifest";
type Target = "text" | "file";

const STATUSES = ["MATCH", "MISMATCH", "MISSING", "UNREADABLE", "CHANGED_DURING_READ", "INVALID_ENTRY", "SKIPPED", "CANCELLED", "EXTRA"];

export function verifyView(ctx: Ctx): View {
  let mode: Mode = "digest";
  let target: Target = "text";
  let algorithm = "sha256";
  let expected = "";
  let filePath = "";
  let fmt: TextHashRequest["format"] = "utf8";
  let le: TextHashRequest["lineEnding"] = "asis";
  let manifests: { info: ManifestInfo; algorithm: string }[] = [];
  let root = "";
  let rootExplicit = false;
  let reportExtra = false;
  let jobId = "";
  let fileJob = false;

  const modeSeg = new Segmented<Mode>(
    "Verification mode",
    [
      { value: "digest", label: "Expected digest", title: "Compare one expected digest with text or a file" },
      { value: "manifest", label: "Sidecar / manifest", title: "Verify the entries of checksum files" },
    ],
    mode,
    (v) => {
      mode = v;
      paintMode();
    },
  );

  // ---------- digest mode ----------
  const targetSeg = new Segmented<Target>(
    "Compare against",
    [
      { value: "text", label: "Text" },
      { value: "file", label: "File" },
    ],
    target,
    (v) => {
      target = v;
      paintTarget();
    },
  );
  const algSel = algorithmSelect(ctx.algorithms, "Algorithm", algorithm, (v) => (algorithm = v));
  const expField = textField("Expected digest", "", (v) => {
    expected = v;
    expField.setError("");
  }, { placeholder: "hex (any case) or standard Base64", mono: true });
  const textInput = h("textarea", { class: "editor editor-sm mono", spellcheck: "false", "aria-label": "Text to verify" });
  const fmtSeg = new Segmented<TextHashRequest["format"]>(
    "Input format",
    [
      { value: "utf8", label: "UTF-8" },
      { value: "hex", label: "Hex" },
      { value: "base64", label: "Base64" },
    ],
    fmt,
    (v) => {
      fmt = v;
      leSel.input.disabled = v !== "utf8";
    },
  );
  const leSel = select<TextHashRequest["lineEnding"]>(
    "Line breaks",
    [
      { value: "asis", label: "As received (LF)" },
      { value: "lf", label: "Convert to LF" },
      { value: "crlf", label: "Convert to CRLF" },
    ],
    le,
    (v) => (le = v),
  );
  const textBox = h("div", { class: "stack-sm" }, h("div", { class: "row gap wrap" }, fmtSeg.el, leSel.el), textInput, h("p", { class: "hint" }, "Same byte semantics as the Text workspace."));
  const filePathEl = h("div", { class: "path mono" }, "No file selected");
  const fileBox = h("div", { class: "row gap align-end", hidden: true }, h("div", { class: "field grow" }, h("span", { class: "label" }, "File"), filePathEl), button("Choose file…", () => void pickFile(), { kbd: "Ctrl+O" }));
  const compareOut = h("div", { class: "compare-out", "aria-live": "polite" });
  const digestPanel = h(
    "section",
    { class: "panel" },
    h("div", { class: "row gap wrap align-end" }, h("div", { class: "field" }, h("span", { class: "label" }, "Target"), targetSeg.el), algSel.el),
    textBox,
    fileBox,
    expField.el,
    compareOut,
  );

  // ---------- manifest mode ----------
  const manifestList = h("div", { class: "stack-sm" });
  const rootEl = h("div", { class: "path mono" }, "—");
  const extra = checkbox("Report extra files not listed in the manifest", reportExtra, (v) => (reportExtra = v), "Extra files do not invalidate matched entries; they are listed separately");
  const manifestPanel = h(
    "section",
    { class: "panel", hidden: true },
    h("div", { class: "row gap" }, button("Select manifest(s)…", () => void pickManifests(), { kbd: "Ctrl+O" }), button("Clear", () => {
      manifests = [];
      paintManifests();
    }, { small: true, kind: "ghost" })),
    manifestList,
    h(
      "div",
      { class: "row gap wrap align-end" },
      h("div", { class: "field grow" }, h("span", { class: "label" }, "Root for relative paths"), rootEl),
      button("Choose root…", () => void pickRoot(), { small: true }),
    ),
    h("p", { class: "hint" }, "Paths in a manifest are resolved only inside this root; unsafe or escaping paths are reported as INVALID_ENTRY. A matching manifest shows integrity relative to that manifest, not authenticity — only trust manifests from a trusted source."),
    extra.el,
  );

  const verifyBtn = button("Verify", () => void verify(), { kind: "primary", kbd: "Ctrl+Enter" });

  // ---------- results ----------
  const bar = new JobBar(ctx.jobs, { rateLabel: "effective", unit: "entries" });
  const aggregate = h("div", { class: "aggregate", "aria-live": "polite" });
  const countsRow = h("div", { class: "row gap wrap" });
  let statusFilter = "";
  const search = textField("Search", "", (v) => table.setFilter(statusFilter || v), { placeholder: "path or detail" });
  const cols: Column<VerifyRow>[] = [
    { key: "status", label: "Status", render: (r) => statusTag(r.status) },
    { key: "path", label: "Path", cls: "mono name", render: (r) => r.path, title: (r) => r.path },
    { key: "alg", label: "Algorithm", render: (r) => ctx.alg(r.algorithmId)?.name ?? r.algorithmId },
    { key: "detail", label: "Detail", render: (r) => r.detail },
    { key: "src", label: "Manifest", cls: "muted", render: (r) => (r.manifest ? `${r.manifest}${r.line ? ":" + r.line : ""}` : "") },
  ];
  const table = new PagedTable<VerifyRow>(cols, (o, l, f) => api.page<VerifyRow>(jobId, o, l, f), {
    label: "Verification results",
    rowKey: (r) => r.index,
    detail: (r) => sideBySide(r.expected, r.actual, r.status),
  });
  table.emptyText = "No entries match.";
  const resultsPanel = h(
    "section",
    { class: "panel", hidden: true },
    aggregate,
    countsRow,
    h("div", { class: "row gap wrap align-end" }, search.el, h("span", { class: "grow" }),
      button("Copy failure report", () => void copyFailures(), { small: true }),
      button("Export failures…", () => void exportAs(true), { small: true }),
      button("Export all…", () => void exportAs(false), { small: true })),
    table.el,
  );

  function sideBySide(exp: string, act: string, status: string): HTMLElement {
    return h(
      "div",
      { class: "sbs" },
      h("div", null, h("div", { class: "label" }, "Expected"), h("div", { class: "mono digest-value-inline" }, exp || "—")),
      h("div", null, h("div", { class: "label" }, "Actual"), h("div", { class: "mono digest-value-inline" + (status === "MISMATCH" ? " error-text" : "") }, act || "—")),
    );
  }

  function paintMode(): void {
    show(digestPanel, mode === "digest");
    show(manifestPanel, mode === "manifest");
  }

  function paintTarget(): void {
    show(textBox, target === "text");
    show(fileBox, target === "file");
  }

  async function pickFile(): Promise<void> {
    try {
      const p = await api.selectFile("Choose a file to verify");
      if (p) setFile(p);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  function setFile(p: string): void {
    filePath = p;
    filePathEl.textContent = p;
    filePathEl.title = p;
  }

  async function pickManifests(): Promise<void> {
    try {
      const infos = await api.selectManifests();
      if (infos?.length) addManifests(infos);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  function addManifests(infos: ManifestInfo[]): void {
    for (const info of infos) {
      if (manifests.some((m) => m.info.path.toLowerCase() === info.path.toLowerCase())) continue;
      const det = info.detected ?? [];
      manifests.push({ info, algorithm: det.length === 1 ? det[0]!.id : "" });
    }
    if (!rootExplicit && manifests[0]) root = manifests[0].info.dir;
    paintManifests();
  }

  async function pickRoot(): Promise<void> {
    try {
      const p = await api.selectFolder("Choose the root folder that manifest paths are relative to");
      if (p) {
        root = p;
        rootExplicit = true;
        paintManifests();
      }
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  function paintManifests(): void {
    rootEl.textContent = root ? root + (rootExplicit ? "" : "  (folder of the first manifest)") : "—";
    if (manifests.length === 0) {
      replace(manifestList, empty("No checksum files selected", "Select or drop SHA256SUMS-style manifests or <file>.sha256 sidecars."));
      return;
    }
    replace(
      manifestList,
      manifests.map((m, i) => {
        const det = m.info.detected ?? [];
        const cand = m.info.candidates ?? [];
        let control: HTMLElement;
        if (m.info.error) {
          control = h("span", { class: "error-text" }, m.info.error);
        } else if (det.length === 1) {
          control = h("span", null, `${det[0]!.name} (from file name)`);
        } else {
          const only = (det.length > 1 ? det : cand.length ? cand : ctx.algorithms).map((a) => a.id);
          const sel = algorithmSelect(ctx.algorithms, "Algorithm (required)", m.algorithm, (v) => (m.algorithm = v), { placeholder: "Choose…", only });
          control = h("div", { class: "stack-sm" }, sel.el, h("div", { class: "hint" }, cand.length ? `Digest length ${m.info.firstDigestHexLen / 2} bytes matches ${plural(cand.length, "algorithm")}. Length alone cannot identify the algorithm.` : "The algorithm could not be derived from the file name."));
        }
        return h(
          "div",
          { class: "manifest-item" },
          h("div", { class: "grow" }, h("div", { class: "mono", title: m.info.path }, m.info.name), h("div", { class: "muted small" }, `${bytesShort(m.info.size)} · ${m.info.dir}`)),
          control,
          button("Remove", () => {
            manifests.splice(i, 1);
            paintManifests();
          }, { small: true, kind: "ghost" }),
        );
      }),
    );
  }

  async function verify(): Promise<void> {
    if (mode === "digest") {
      if (!algorithm) return expField.setError("Choose the algorithm explicitly.");
      if (!expected.trim()) return expField.setError("Enter the expected digest.");
      if (target === "text") return verifyText();
      if (!filePath) return toast("Choose a file first", "error");
      return startJob({ mode: "file", path: filePath, algorithm, expected, manifests: [], root: "", reportExtra: false }, true);
    }
    if (manifests.length === 0) return toast("Select at least one checksum file", "error");
    const bad = manifests.find((m) => !m.info.error && !m.algorithm && (m.info.detected ?? []).length !== 1);
    if (bad) return toast(`Choose the algorithm for ${bad.info.name}`, "error");
    const valid = manifests.filter((m) => !m.info.error);
    if (valid.length === 0) return toast("None of the selected files can be read", "error");
    await startJob(
      {
        mode: "manifest",
        path: "",
        algorithm: "",
        expected: "",
        manifests: valid.map((m) => ({ path: m.info.path, algorithm: m.algorithm || m.info.detected[0]!.id })),
        root,
        reportExtra,
      },
      false,
    );
  }

  async function verifyText(): Promise<void> {
    const i = fmt === "utf8" ? firstLoneSurrogate(textInput.value) : -1;
    if (i >= 0) return toast(`Text contains an unpaired surrogate at position ${i + 1}`, "error");
    try {
      const r = await api.verifyText({ input: textInput.value, format: fmt, lineEnding: le, algorithm, expected });
      paintCompare(r);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  function paintCompare(r: CompareResult): void {
    if (!r.ok) {
      expField.setError(r.error);
      replace(compareOut);
      return;
    }
    replace(
      compareOut,
      h("div", { class: "aggregate " + (r.match ? "agg-ok" : "agg-err") }, statusTag(r.match ? "MATCH" : "MISMATCH"), h("span", null, r.match ? "The computed digest equals the expected value." : "The computed digest differs from the expected value.")),
      sideBySide(r.expectedHex, r.actualHex, r.match ? "MATCH" : "MISMATCH"),
      h("p", { class: "hint" }, `Expected value parsed as ${r.expectedFormat}. ${r.bytes ? groupInt(r.bytes) + " bytes hashed." : ""}`),
    );
  }

  async function startJob(req: Parameters<typeof api.startVerify>[0], isFile: boolean): Promise<void> {
    try {
      const ref = await api.startVerify(req);
      jobId = ref.jobId;
      fileJob = isFile;
      ctx.pin("verify", jobId);
      void ctx.prune();
      replace(compareOut);
      show(resultsPanel, true);
      replace(aggregate, h("span", { class: "muted" }, "Verifying…"));
      replace(countsRow);
      table.reset();
      bar.bind(jobId);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  let reloadTimer: ReturnType<typeof setTimeout> | null = null;
  bar.onUpdate = (s: Snapshot) => {
    if (reloadTimer === null) {
      reloadTimer = setTimeout(() => {
        reloadTimer = null;
        void table.reload();
      }, isTerminal(s.state) ? 0 : 400);
    }
    if (isTerminal(s.state) && s.jobId === jobId) void api.result<VerifyResult>(jobId).then((r) => paintAggregate(s, r));
  };

  function paintAggregate(s: Snapshot, r: VerifyResult | null): void {
    if (!r) {
      replace(aggregate, notice("error", s.error || "Verification did not produce a result."));
      return;
    }
    const text: Record<string, string> = {
      PASS: "Every valid expected entry matched.",
      FAIL: "At least one entry did not match or could not be checked.",
      EMPTY: "The manifest contains zero entries. Nothing was verified; this is not a security assertion.",
      CANCELLED: "Verification was cancelled. Results are incomplete.",
    };
    replace(
      aggregate,
      h("div", { class: `aggregate agg-${r.aggregate === "PASS" ? "ok" : r.aggregate === "FAIL" ? "err" : "warn"}` }, statusTag(r.aggregate), h("span", null, text[r.aggregate] ?? ""), h("span", { class: "muted" }, `${plural(r.entries, "entry", "entries")}`)),
      r.warnings?.length ? notice("warn", r.warnings.join(" · ")) : null,
    );
    const chips: HTMLElement[] = [];
    const all = button(`All ${groupInt(r.entries)}`, () => setStatus(""), { small: true, kind: statusFilter === "" ? "primary" : "plain" });
    chips.push(all);
    for (const k of STATUSES) {
      const n = r.counts?.[k] ?? 0;
      if (!n) continue;
      chips.push(button(h("span", null, statusTag(k), ` ${groupInt(n)}`), () => setStatus(k), { small: true, kind: statusFilter === k ? "primary" : "plain", title: `Show only ${k}` }));
    }
    replace(countsRow, chips);
    if (fileJob) {
      void api.page<VerifyRow>(jobId, 0, 1, "").then((p) => {
        const row = p.rows[0];
        if (row) aggregate.appendChild(sideBySide(row.expected, row.actual, row.status));
      });
    }
    function setStatus(k: string): void {
      statusFilter = k;
      search.input.value = "";
      table.setFilter(k);
      paintAggregate(s, r);
    }
  }

  async function failureRows(): Promise<VerifyRow[]> {
    const out: VerifyRow[] = [];
    let off = 0;
    for (;;) {
      const p = await api.page<VerifyRow>(jobId, off, 500, "");
      out.push(...p.rows.filter((r) => r.status !== "MATCH"));
      off += p.rows.length;
      if (p.rows.length === 0 || off >= p.total || out.length > 5000) break;
    }
    return out;
  }

  async function copyFailures(): Promise<void> {
    if (!jobId) return;
    const rows = await failureRows();
    if (rows.length === 0) return toast("No failures to copy", "info");
    const text = rows.map((r) => `${r.status}\t${r.path}\t${r.algorithmId}\t${r.detail}`).join("\n") + "\n";
    await copyText(text, `${plural(rows.length, "failure")}`);
  }

  async function exportAs(onlyFailures: boolean): Promise<void> {
    if (!jobId) return;
    const f = await chooseDialog(
      onlyFailures ? "Export failures" : "Export verification report",
      h("p", null, "CSV output neutralizes cells that spreadsheet programs could execute as formulas."),
      [
        { value: "json", label: "JSON" },
        { value: "tsv", label: "TSV" },
        { value: "csv", label: "CSV", kind: "primary" },
      ],
    );
    if (!f) return;
    try {
      const p = await api.exportResults({ jobId, format: f, raw: false, onlyFailures });
      if (p) toast(`Saved ${p}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  paintMode();
  paintTarget();
  paintManifests();

  const el = h("div", { class: "stack" }, h("div", { class: "row" }, modeSeg.el), digestPanel, manifestPanel, bar.el, resultsPanel);

  return {
    id: "verify",
    title: "Verify",
    purpose: "Check data against expected digests or checksum manifests. Matching proves integrity relative to the expected values, not authenticity.",
    el,
    actions: verifyBtn,
    run: () => void verify(),
    open: () => void (mode === "manifest" ? pickManifests() : target === "file" ? pickFile() : undefined),
    focus: () => (mode === "digest" ? (target === "text" ? textInput.focus() : expField.input.focus()) : undefined),
    drop: (ev: DropEvent) => {
      if (ev.dirs.length && mode === "manifest") {
        root = ev.dirs[0]!;
        rootExplicit = true;
        paintManifests();
      }
      if (!ev.files.length) return;
      if (mode === "digest") {
        target = "file";
        targetSeg.set("file");
        paintTarget();
        setFile(ev.files[0]!);
        return;
      }
      void Promise.all(ev.files.map((p) => api.inspectManifest(p).catch((e) => ({ path: p, name: p, dir: "", size: "0", detected: [], candidates: [], firstDigestHexLen: 0, error: errorText(e) }) as ManifestInfo))).then(addManifests);
    },
  };
}
