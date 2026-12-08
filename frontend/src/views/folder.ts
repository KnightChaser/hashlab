// 03 Folder: scan, preview and generate GNU-compatible manifests/sidecars.

import { api, errorText, type DropEvent, type FolderResult, type FolderRow, type FolderScanRequest, type ScanPlan, type Snapshot, type SkippedItem } from "../api";
import {
  AlgorithmPicker,
  button,
  checkbox,
  chooseDialog,
  confirmDialog,
  copyText,
  kv,
  notice,
  PagedTable,
  pathList,
  Segmented,
  select,
  statusTag,
  textField,
  toast,
  type Column,
} from "../components";
import type { Ctx, View } from "../context";
import { h, replace, show } from "../dom";
import { bytesFull, bytesShort, digestText, groupInt, plural, splitList, type DigestView } from "../format";
import { isTerminal } from "../jobs";
import { JobBar } from "../jobbar";

type Mode = FolderScanRequest["outputMode"];

export function folderView(ctx: Ctx): View {
  const st = ctx.settings.value;
  const req: FolderScanRequest = {
    root: "",
    recursive: st.recursiveDefault,
    includeGlobs: [],
    excludeGlobs: [],
    includeExtensions: [],
    excludeExtensions: [],
    excludeHidden: st.excludeHidden,
    excludeSystem: false,
    includeChecksumFiles: false,
    algorithms: [...st.defaultAlgorithms],
    outputMode: "consolidated",
    destDir: "",
    workers: st.workers,
  };
  let scanId = "";
  let genId = "";
  let plan: ScanPlan | null = null;
  let planStale = false;
  let overwrite = false;
  const view = (): DigestView => (ctx.settings.value.outputFormat === "base64" ? "base64" : ctx.settings.value.hexCase);

  // ---- configuration ----
  const rootPath = h("div", { class: "path mono", title: "" }, "No folder selected");
  const destPath = h("div", { class: "path mono" }, "Same as source root");
  const chooseRoot = button("Choose folder…", () => void pickRoot(), { kbd: "Ctrl+O" });
  const chooseDest = button("Other destination…", () => void pickDest(), { small: true });
  const resetDest = button("Use source root", () => {
    req.destDir = "";
    paintDest();
    dirty();
  }, { small: true, kind: "ghost" });
  const destNote = h("p", { class: "hint", hidden: true }, "Manifest paths stay relative to the source root. To verify with GNU tools, run them with the source root as the working directory; in HashLab, select the source root explicitly.");

  const recursive = checkbox("Include subfolders", req.recursive, (v) => {
    req.recursive = v;
    dirty();
  });
  const hidden = checkbox("Exclude hidden files", req.excludeHidden, (v) => {
    req.excludeHidden = v;
    dirty();
  });
  const system = checkbox("Exclude system files", req.excludeSystem, (v) => {
    req.excludeSystem = v;
    dirty();
  });
  const checks = checkbox("Include existing checksum files", req.includeChecksumFiles, (v) => {
    req.includeChecksumFiles = v;
    dirty();
  }, "Planned outputs, existing output paths and HashLab temp files are always excluded");
  const incGlob = textField("Include globs", "", (v) => {
    req.includeGlobs = splitList(v);
    dirty();
  }, { placeholder: "e.g. docs/**, *.pdf", mono: true });
  const excGlob = textField("Exclude globs", "", (v) => {
    req.excludeGlobs = splitList(v);
    dirty();
  }, { placeholder: "e.g. node_modules/**, **/*.tmp", mono: true });
  const incExt = textField("Only extensions", "", (v) => {
    req.includeExtensions = splitList(v);
    dirty();
  }, { placeholder: "e.g. jpg, png", mono: true });
  const excExt = textField("Skip extensions", "", (v) => {
    req.excludeExtensions = splitList(v);
    dirty();
  }, { placeholder: "e.g. bak, log", mono: true });

  const modeSeg = new Segmented<Mode>(
    "Output",
    [
      { value: "consolidated", label: "Manifests", title: "One SUMS manifest per algorithm" },
      { value: "sidecar", label: "Sidecars", title: "<file>.<algorithm> next to every file" },
      { value: "both", label: "Both" },
      { value: "report", label: "Report only", title: "Hash and show results without writing files" },
    ],
    req.outputMode,
    (v) => {
      req.outputMode = v;
      paintDest();
      dirty();
    },
  );
  const picker = new AlgorithmPicker(ctx.algorithms, req.algorithms, (ids) => {
    req.algorithms = ids;
    dirty();
  });

  const scanBtn = button("Scan", () => void scan(), { kind: "primary", kbd: "Ctrl+Enter" });
  const genBtn = button("Generate", () => void generate(), { kind: "primary", disabled: true });

  // ---- scan output ----
  const scanBar = new JobBar(ctx.jobs, { showBytes: false, unit: "files found" });
  const planBox = h("div", { class: "stack-sm" });
  const skipFilter = textField("Filter skipped items", "", (v) => skipTable.setFilter(v), { placeholder: "path or reason" });
  const skipTable = new PagedTable<SkippedItem>(
    [
      { key: "rel", label: "Path", cls: "mono", render: (r) => r.rel },
      { key: "reason", label: "Reason", render: (r) => (r.isError ? h("span", { class: "error-text" }, r.reason) : r.reason) },
    ],
    (o, l, f) => api.page<SkippedItem>(scanId, o, l, f),
    { label: "Skipped items", limit: 50 },
  );
  skipTable.emptyText = "Nothing was skipped.";
  const skipPanel = h("details", { class: "disclosure", hidden: true }, h("summary", null, "Skipped items and scan errors"), skipFilter.el, skipTable.el);
  const planPanel = h("section", { class: "panel", hidden: true }, h("h2", { class: "panel-title" }, "SCAN SUMMARY"), planBox, skipPanel, h("div", { class: "row gap" }, genBtn));

  // ---- generation output ----
  const genBar = new JobBar(ctx.jobs, { rateLabel: "effective disk + hash throughput", showAlgBytes: true });
  const publishBox = h("div", { class: "stack-sm" });
  const statusFilter = select<string>(
    "Show",
    [
      { value: "", label: "All files" },
      { value: "ok", label: "Completed" },
      { value: "failed", label: "Failed" },
      { value: "changed", label: "Changed during read" },
      { value: "cancelled", label: "Cancelled" },
    ],
    "",
    (v) => genTable.setFilter(v),
  );
  const genCols: Column<FolderRow>[] = [
    { key: "rel", label: "Relative path", cls: "mono name", render: (r) => r.rel, title: (r) => r.rel },
    { key: "size", label: "Size", cls: "num", render: (r) => bytesShort(r.size) },
    { key: "status", label: "Status", render: (r) => statusTag(r.status) },
    {
      key: "digest",
      label: "First digest",
      cls: "mono digest-cell",
      render: (r) => {
        const d = r.digests[0];
        if (!d) return r.error ? h("span", { class: "error-text" }, r.error) : "";
        return `${d.name} ${digestText(d, view()).slice(0, 16)}…`;
      },
    },
  ];
  const genTable = new PagedTable<FolderRow>(genCols, (o, l, f) => api.page<FolderRow>(genId, o, l, f), {
    label: "Generation results",
    rowKey: (r) => r.index,
    detail: (r) =>
      h(
        "div",
        { class: "detail" },
        r.error ? notice("error", r.error) : null,
        r.digests.map((d) => {
          const v = digestText(d, view());
          return h("div", { class: "digest-line" }, h("span", { class: "digest-name" }, d.name), h("span", { class: "mono digest-value-inline" }, v), button("Copy", () => void copyText(v, `${d.name} of ${r.rel}`), { small: true, kind: "ghost" }));
        }),
      ),
  });
  const genPanel = h(
    "section",
    { class: "panel", hidden: true },
    h("div", { class: "panel-bar" }, h("h2", { class: "panel-title" }, "GENERATION"), h("span", { class: "grow" }), statusFilter.el),
    publishBox,
    genTable.el,
    h(
      "div",
      { class: "row gap wrap" },
      button("Export report CSV", () => void exportAs("csv"), { small: true }),
      button("Export report JSON", () => void exportAs("json"), { small: true }),
    ),
  );

  function dirty(): void {
    if (plan) {
      planStale = true;
      paintPlan();
    }
    scanBtn.disabled = req.root === "";
  }

  function paintDest(): void {
    const consolidated = req.outputMode === "consolidated" || req.outputMode === "both";
    show(chooseDest, consolidated);
    show(resetDest, consolidated && req.destDir !== "");
    destPath.textContent = !consolidated ? (req.outputMode === "report" ? "No files will be written" : "Next to each source file") : req.destDir || "Same as source root";
    destPath.title = req.destDir;
    show(destNote, consolidated && req.destDir !== "");
  }

  async function pickRoot(): Promise<void> {
    try {
      const p = await api.selectFolder("Choose the folder to hash");
      if (p) setRoot(p);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  function setRoot(p: string): void {
    req.root = p;
    rootPath.textContent = p;
    rootPath.title = p;
    dirty();
  }

  async function pickDest(): Promise<void> {
    try {
      const p = await api.selectFolder("Choose where to save manifests");
      if (p) {
        req.destDir = p;
        paintDest();
        dirty();
      }
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  async function scan(): Promise<void> {
    if (!req.root) return toast("Choose a folder first", "error");
    if (req.algorithms.length === 0) return toast("Select at least one algorithm", "error");
    if (ctx.jobs.activeHeavy()) return toast("Another job is running; wait or cancel it first", "error");
    try {
      const ref = await api.startFolderScan({ ...req, workers: ctx.settings.value.workers });
      scanId = ref.jobId;
      ctx.pin("folder-scan", scanId);
      void ctx.prune();
      plan = null;
      planStale = false;
      overwrite = false;
      show(planPanel, true);
      replace(planBox, h("p", { class: "muted" }, "Scanning… no files are written during a scan."));
      genBtn.disabled = true;
      skipTable.reset();
      show(skipPanel, false);
      scanBar.bind(scanId);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  scanBar.onUpdate = (s: Snapshot) => {
    if (!isTerminal(s.state) || s.jobId !== scanId || plan) return;
    if (s.state !== "completed" && s.state !== "completed_with_errors") {
      replace(planBox, notice(s.state === "failed" ? "error" : "warn", s.state === "failed" ? `Scan failed: ${s.error}` : "Scan cancelled. Nothing was written."));
      return;
    }
    void api.result<ScanPlan>(scanId).then((p) => {
      plan = p;
      paintPlan();
      show(skipPanel, true);
      void skipTable.reload();
    });
  };

  function paintPlan(): void {
    if (!plan) return;
    const p = plan;
    const sidecarCount = req.outputMode === "sidecar" || req.outputMode === "both";
    const reasons = Object.entries(p.skipReasons ?? {}).sort((a, b) => b[1] - a[1]);
    const ow = checkbox(`Approve replacing ${plural(p.conflictCount, "existing output")}`, overwrite, (v) => {
      overwrite = v;
      paintGen();
    });
    replace(
      planBox,
      planStale ? notice("warn", "Options changed after this scan. Scan again before generating.") : null,
      p.blocked ? notice("error", p.blocked) : null,
      kv([
        ["Root", h("span", { class: "mono" }, p.root)],
        ["Files (estimate)", groupInt(p.files)],
        ["Total size (estimate)", bytesFull(p.totalBytes)],
        ["Folders scanned", groupInt(p.directories)],
        ["Skipped", `${groupInt(p.skippedCount)}${reasons.length ? " — " + reasons.map(([r, n]) => `${r}: ${groupInt(n)}`).join(", ") : ""}`],
        ["Scan errors", p.scanErrors ? h("span", { class: "error-text" }, groupInt(p.scanErrors)) : "0"],
        ["Algorithms", p.algorithms.map((id) => ctx.alg(id)?.name ?? id).join(", ")],
        ["Outputs", p.outputMode === "report" ? "None (report only)" : plural(p.outputCount, "file")],
      ]),
      sidecarCount && p.outputMode !== "report"
        ? h("p", { class: "hint" }, `${groupInt(p.files)} source files × ${plural(p.algorithms.length, "algorithm")} = up to ${groupInt(p.files * p.algorithms.length)} sidecar files`)
        : null,
      p.destInsideRoot === false && p.outputMode !== "sidecar" && p.outputMode !== "report" ? notice("info", "Manifests are saved outside the source root. Paths inside remain relative to the source root.") : null,
      p.outputsPreview?.length ? h("details", { class: "disclosure" }, h("summary", null, `Planned outputs (${groupInt(p.outputCount)})`), pathList(p.outputsPreview.map((o) => o.path + (o.exists ? "  (exists)" : "")), 20)) : null,
      p.conflictCount
        ? h(
            "div",
            { class: "stack-sm" },
            notice("warn", `${plural(p.conflictCount, "planned output")} already exist. Existing files are never deleted; they are replaced atomically only with approval.`),
            pathList(p.conflicts.map((c) => c.path), 8),
            ow.el,
          )
        : null,
      p.scanErrors ? notice("warn", "Strict publication: because the scan had errors, generation can show results but will not publish final outputs.") : null,
      h("p", { class: "hint" }, "Counts are estimates of a live filesystem. Files added or removed after scanning are not tracked."),
    );
    paintGen();
  }

  function paintGen(): void {
    const p = plan;
    genBtn.disabled = !p || planStale || p.blocked !== "" || (p.conflictCount > 0 && !overwrite) || !!ctx.jobs.activeHeavy();
    genBtn.title = !p ? "Scan first" : planStale ? "Scan again: options changed" : p.blocked || (p.conflictCount > 0 && !overwrite ? "Approve replacing existing outputs, or choose another destination" : "");
  }

  async function generate(): Promise<void> {
    if (!plan || genBtn.disabled) return;
    try {
      const ref = await api.startFolderGenerate(scanId, overwrite);
      genId = ref.jobId;
      ctx.pin("folder-gen", genId);
      show(genPanel, true);
      genTable.reset();
      replace(publishBox, h("p", { class: "muted" }, "Hashing… outputs are published only after every file succeeds."));
      genBar.bind(genId);
      genBtn.disabled = true;
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  let reloadTimer: ReturnType<typeof setTimeout> | null = null;
  genBar.onUpdate = (s: Snapshot) => {
    if (reloadTimer === null) {
      reloadTimer = setTimeout(() => {
        reloadTimer = null;
        void genTable.reload();
      }, isTerminal(s.state) ? 0 : 400);
    }
    if (isTerminal(s.state) && s.jobId === genId) {
      paintGen();
      void api.result<FolderResult>(genId).then((r) => paintPublish(s, r));
    }
  };

  function paintPublish(s: Snapshot, r: FolderResult | null): void {
    if (!r) {
      replace(publishBox, notice("error", s.error || "Generation did not produce a result."));
      return;
    }
    const pub = r.publish;
    replace(
      publishBox,
      h(
        "div",
        { class: "counts" },
        countEl("Files", groupInt(r.files)),
        countEl("OK", groupInt(r.ok)),
        countEl("Failed", groupInt(r.failed)),
        countEl("Changed", groupInt(r.changed)),
        countEl("Cancelled", groupInt(r.cancelled)),
      ),
      pub.published
        ? notice("ok", `Published ${plural(pub.committed?.length ?? 0, "file")}.`)
        : notice(s.state === "cancelled" ? "warn" : "error", pub.reason || "Nothing was published."),
      pub.committed?.length ? h("details", { class: "disclosure" }, h("summary", null, `Committed files (${groupInt(pub.committed.length)})`), pathList(pub.committed, 30)) : null,
      pub.failed?.length ? h("div", { class: "stack-sm" }, notice("error", `${plural(pub.failed.length, "file")} could not be written. Publication is not a transaction; the files listed as committed were written.`), pathList(pub.failed, 12)) : null,
      !pub.published && s.state !== "cancelled" && req.outputMode !== "report" && r.ok > 0
        ? h(
            "div",
            { class: "row gap" },
            button("Export partial…", () => void exportPartial(), { title: "Write .partial manifests of successful files plus an error report to a folder you choose" }),
            h("span", { class: "hint" }, "Writes <name>.partial files and HashLab-error-report.partial.txt. They are never named as final manifests."),
          )
        : null,
    );
  }

  async function exportPartial(): Promise<void> {
    const ok = await confirmDialog({
      title: "Export partial results",
      body: h("p", null, "Only files that hashed successfully and stayed stable are included. The output names end in .partial so they are not mistaken for complete manifests."),
      confirm: "Choose folder…",
    });
    if (!ok) return;
    try {
      const rep = await api.exportPartial(genId);
      if (rep.committed?.length) toast(`Wrote ${plural(rep.committed.length, "file")}`, "ok");
      else if (rep.reason) toast(rep.reason, rep.reason.includes("cancelled") ? "info" : "error");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  async function exportAs(format: "csv" | "json"): Promise<void> {
    if (!genId) return;
    let raw = false;
    if (format === "csv") {
      const m = await chooseDialog(
        "Export CSV",
        h("p", null, "Safe mode neutralizes cells that spreadsheet programs could execute as formulas. Raw mode writes paths unchanged."),
        [
          { value: "raw", label: "Raw (unsafe for spreadsheets)", kind: "ghost" },
          { value: "safe", label: "Safe for spreadsheets", kind: "primary" },
        ],
      );
      if (m === null) return;
      raw = m === "raw";
    }
    try {
      const p = await api.exportResults({ jobId: genId, format, raw, onlyFailures: false });
      if (p) toast(`Saved ${p}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  ctx.jobs.onAny(() => paintGen());
  paintDest();
  scanBtn.disabled = true;

  const el = h(
    "div",
    { class: "stack" },
    h(
      "section",
      { class: "panel" },
      h("div", { class: "row gap wrap align-end" }, h("div", { class: "field grow" }, h("span", { class: "label" }, "Source root"), rootPath), chooseRoot),
      h("div", { class: "row gap wrap" }, recursive.el, hidden.el, system.el, checks.el),
      h("details", { class: "disclosure" }, h("summary", null, "Filters"), h("div", { class: "grid2" }, incGlob.el, excGlob.el, incExt.el, excExt.el), h("p", { class: "hint" }, "Globs match slash-separated paths relative to the root, case-insensitively. * matches within one folder, ** across folders. Reparse points, junctions and links are always skipped.")),
    ),
    h(
      "section",
      { class: "panel" },
      h("div", { class: "row gap wrap align-end" }, h("div", { class: "field" }, h("span", { class: "label" }, "Output"), modeSeg.el), h("div", { class: "field grow" }, h("span", { class: "label" }, "Destination"), destPath), chooseDest, resetDest),
      destNote,
      picker.el,
    ),
    scanBar.el,
    planPanel,
    genBar.el,
    genPanel,
  );

  return {
    id: "folder",
    title: "Folder manifests",
    purpose: "Scan a folder, review what will be written, then generate GNU-compatible checksum manifests or sidecars.",
    el,
    actions: scanBtn,
    open: () => void pickRoot(),
    focus: () => chooseRoot.focus(),
    run: () => void (plan && !planStale && !genBtn.disabled ? generate() : scan()),
    drop: (ev: DropEvent) => {
      const d = ev.dirs[0];
      if (d) {
        setRoot(d);
        if (ev.dirs.length > 1) toast("Only the first dropped folder was used", "info");
      } else if (ev.files.length) toast("Drop a folder here; files belong in the Files workspace", "info");
    },
  };
}

function countEl(k: string, v: string): HTMLElement {
  return h("div", { class: "count" }, h("div", { class: "count-k" }, k), h("div", { class: "count-v mono" }, v));
}
