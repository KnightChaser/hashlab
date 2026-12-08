// 02 Files: hash selected regular files in one streaming pass per file.

import { api, errorText, type DropEvent, type FileRow, type Snapshot } from "../api";
import {
  AlgorithmPicker,
  button,
  checkbox,
  chooseDialog,
  confirmDialog,
  copyText,
  empty,
  notice,
  PagedTable,
  pathList,
  select,
  statusTag,
  toast,
  type Column,
} from "../components";
import type { Ctx, View } from "../context";
import { h, replace, show } from "../dom";
import { bytesShort, digestText, duration, groupInt, plural, rate, toBig, type DigestView } from "../format";
import { isTerminal } from "../jobs";
import { JobBar } from "../jobbar";

export function filesView(ctx: Ctx): View {
  let algs = [...ctx.settings.value.defaultAlgorithms];
  let queue: string[] = [];
  let jobId = "";
  let running = false;
  const view = (): DigestView => (ctx.settings.value.outputFormat === "base64" ? "base64" : ctx.settings.value.hexCase);

  const picker = new AlgorithmPicker(ctx.algorithms, algs, (ids) => {
    algs = ids;
    paintQueue();
  });
  const queueBox = h("div", { class: "queue" });
  const startBtn = button("Hash files", () => void start(), { kind: "primary", kbd: "Ctrl+Enter" });
  const addBtn = button("Add files…", () => void add(), { kbd: "Ctrl+O" });
  const clearQueueBtn = button("Clear list", () => {
    queue = [];
    paintQueue();
  }, { small: true, kind: "ghost" });

  const drop = h(
    "div",
    { class: "dropzone", tabindex: "0", role: "button", "aria-label": "Add files: drop files here or press Enter to open a dialog" },
    h("div", { class: "dropzone-title" }, "Drop files here"),
    h("div", { class: "muted" }, "or use Add files. Only regular local files are accepted; links and devices are rejected."),
  );
  drop.addEventListener("click", () => void add());
  drop.addEventListener("keydown", (e) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      void add();
    }
  });

  const bar = new JobBar(ctx.jobs, { rateLabel: "effective disk + hash throughput", showAlgBytes: true });
  const summary = h("div", { class: "summary" });
  const filter = select<string>(
    "Show",
    [
      { value: "", label: "All files" },
      { value: "ok", label: "Completed" },
      { value: "failed", label: "Failed" },
      { value: "changed", label: "Changed during read" },
      { value: "cancelled", label: "Cancelled" },
    ],
    "",
    (v) => table.setFilter(v),
  );

  const columns: Column<FileRow>[] = [
    { key: "i", label: "#", cls: "num narrow", render: (r) => String(r.index + 1) },
    { key: "name", label: "Name", cls: "name", render: (r) => r.name, title: (r) => r.path },
    { key: "size", label: "Size", cls: "num", render: (r) => bytesShort(r.size), title: (r) => `${groupInt(r.size)} bytes` },
    { key: "status", label: "Status", render: (r) => statusTag(r.status) },
    {
      key: "progress",
      label: "Progress",
      cls: "num",
      render: (r) => {
        const sz = toBig(r.size);
        if (r.status === "ok") return "100 %";
        if (sz === 0n) return "—";
        return `${Math.floor((Number(toBig(r.bytesDone)) / Number(sz)) * 100)} %`;
      },
    },
    {
      key: "digest",
      label: "First digest",
      cls: "mono digest-cell",
      render: (r) => {
        const d = r.digests[0];
        if (!d) return r.error ? h("span", { class: "error-text" }, r.error) : "";
        return h("span", { title: `${d.name}: ${digestText(d, view())}` }, `${d.name} ${digestText(d, view()).slice(0, 16)}…`);
      },
    },
    { key: "elapsed", label: "Elapsed", cls: "num", render: (r) => (r.elapsedMs > 0 ? duration(r.elapsedMs) : "—") },
    { key: "rate", label: "Rate", cls: "num", render: (r) => rate(r.rateBps), title: () => "Effective disk + hash throughput" },
  ];

  const table = new PagedTable<FileRow>(columns, (o, l, f) => api.page<FileRow>(jobId, o, l, f), {
    label: "File results",
    rowKey: (r) => r.index,
    detail: (r) => detail(r),
  });
  table.emptyText = "No files match this filter.";

  const exportRow = h(
    "div",
    { class: "row gap wrap" },
    button("Export CSV", () => void exportAs("csv"), { small: true }),
    button("Export TSV", () => void exportAs("tsv"), { small: true }),
    button("Export JSON", () => void exportAs("json"), { small: true }),
    button("Write sidecar files…", () => void sidecars(), { small: true, title: "Write <file>.sha256 etc. next to each file after confirmation" }),
  );
  const resultsPanel = h(
    "section",
    { class: "panel", hidden: true },
    h("div", { class: "panel-bar" }, h("h2", { class: "panel-title" }, "RESULTS"), h("span", { class: "grow" }), filter.el),
    summary,
    table.el,
    exportRow,
  );

  function detail(r: FileRow): HTMLElement {
    const out = h("div", { class: "detail" });
    out.appendChild(h("div", { class: "muted mono small" }, r.path));
    if (r.error) out.appendChild(notice("error", r.error));
    if (r.digests.length === 0) {
      if (!r.error) out.appendChild(h("p", { class: "muted" }, r.status === "ok" ? "No digests." : "Digests appear only after the file completes successfully."));
      return out;
    }
    for (const d of r.digests) {
      const v = digestText(d, view());
      out.appendChild(
        h(
          "div",
          { class: "digest-line" },
          h("span", { class: "digest-name" }, d.name),
          h("span", { class: "mono digest-value-inline" }, v),
          button("Copy", () => void copyText(v, `${d.name} of ${r.name}`), { small: true, kind: "ghost" }),
        ),
      );
    }
    // Compare with an expected value.
    const algSel = select<string>("Algorithm", r.digests.map((d) => ({ value: d.algorithmId, label: d.name })), r.digests[0]!.algorithmId, () => {});
    const exp = h("input", { type: "text", class: "mono grow-input", placeholder: "Expected digest (hex or Base64)", spellcheck: "false", "aria-label": "Expected digest" });
    const res = h("span", { "aria-live": "polite" });
    const cmp = button("Compare", async () => {
      const d = r.digests.find((x) => x.algorithmId === algSel.input.value);
      if (!d) return;
      try {
        const c = await api.compareDigest(d.algorithmId, exp.value, d.hex);
        replace(res, c.ok ? statusTag(c.match ? "MATCH" : "MISMATCH") : h("span", { class: "error-text" }, c.error));
      } catch (e) {
        replace(res, h("span", { class: "error-text" }, errorText(e)));
      }
    }, { small: true });
    exp.addEventListener("keydown", (e) => {
      if (e.key === "Enter") cmp.click();
    });
    out.appendChild(h("div", { class: "row gap wrap compare" }, algSel.el, exp, cmp, res));
    return out;
  }

  function addPaths(ps: string[]): void {
    const seen = new Set(queue.map((p) => p.toLowerCase()));
    let dup = 0;
    for (const p of ps) {
      const k = p.toLowerCase();
      if (seen.has(k)) {
        dup++;
        continue;
      }
      seen.add(k);
      queue.push(p);
    }
    if (dup) toast(`${plural(dup, "duplicate path")} skipped`);
    paintQueue();
  }

  async function add(): Promise<void> {
    try {
      const ps = await api.selectFiles("Add files to hash");
      if (ps && ps.length) addPaths(ps);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  function paintQueue(): void {
    startBtn.disabled = running || queue.length === 0 || algs.length === 0;
    if (queue.length === 0) {
      replace(queueBox, h("p", { class: "muted" }, "No files selected."));
      show(clearQueueBtn, false);
      return;
    }
    show(clearQueueBtn, true);
    const shown = queue.slice(0, 200);
    replace(
      queueBox,
      h("div", { class: "muted small" }, `${plural(queue.length, "file")} × ${plural(algs.length, "algorithm")}`),
      h(
        "ul",
        { class: "queue-list" },
        shown.map((p, i) =>
          h(
            "li",
            null,
            h("span", { class: "mono", title: p }, p),
            button("Remove", () => {
              queue.splice(i, 1);
              paintQueue();
            }, { small: true, kind: "ghost", title: `Remove ${p}` }),
          ),
        ),
      ),
      queue.length > shown.length ? h("div", { class: "muted" }, `… and ${groupInt(queue.length - shown.length)} more`) : null,
    );
  }

  async function start(): Promise<void> {
    if (running || queue.length === 0) return;
    if (algs.length === 0) return toast("Select at least one algorithm", "error");
    try {
      const ref = await api.startFileJob([...queue], algs, ctx.settings.value.workers);
      jobId = ref.jobId;
      ctx.pin("files", jobId);
      void ctx.prune();
      running = true;
      paintQueue();
      show(resultsPanel, true);
      table.reset();
      bar.bind(jobId);
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  let reloadTimer: ReturnType<typeof setTimeout> | null = null;
  bar.onUpdate = (s: Snapshot) => {
    paintSummary(s);
    if (reloadTimer === null) {
      reloadTimer = setTimeout(() => {
        reloadTimer = null;
        void table.reload();
      }, isTerminal(s.state) ? 0 : 300);
    }
    if (isTerminal(s.state) && running) {
      running = false;
      paintQueue();
      exportRow.querySelectorAll("button").forEach((b) => (b.disabled = false));
      toast(`Files job ${s.state.replace(/_/g, " ")}`, s.state === "completed" ? "ok" : "info");
    }
  };

  function paintSummary(s: Snapshot): void {
    const c = s.counters ?? {};
    replace(
      summary,
      h(
        "div",
        { class: "counts" },
        count("Files", `${groupInt(s.filesDone)} / ${groupInt(Math.max(0, s.filesTotal))}`),
        count("OK", groupInt(c["ok"] ?? 0)),
        count("Failed", groupInt(c["failed"] ?? 0)),
        count("Changed", groupInt(c["changed"] ?? 0)),
        count("Physical bytes read", bytesShort(s.bytesDone)),
        count("Algorithm bytes processed", bytesShort(s.algBytes)),
      ),
    );
    exportRow.querySelectorAll("button").forEach((b) => (b.disabled = !isTerminal(s.state)));
  }

  async function exportAs(format: "csv" | "tsv" | "json"): Promise<void> {
    if (!jobId) return;
    let raw = false;
    if (format !== "json") {
      const m = await chooseDialog(
        `Export ${format.toUpperCase()}`,
        [
          h("p", null, "Safe mode prefixes cells that start with = + - @ or control characters with an apostrophe so spreadsheet programs do not execute them as formulas."),
          h("p", { class: "muted" }, "Raw mode writes values unchanged. File names from untrusted sources may then run as formulas when opened in a spreadsheet."),
        ],
        [
          { value: "raw", label: "Raw (unsafe for spreadsheets)", kind: "ghost" },
          { value: "safe", label: "Safe for spreadsheets", kind: "primary" },
        ],
      );
      if (m === null) return;
      raw = m === "raw";
    }
    try {
      const p = await api.exportResults({ jobId, format, raw, onlyFailures: false });
      if (p) toast(`Saved ${p}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  async function sidecars(): Promise<void> {
    if (!jobId) return;
    try {
      const plan = await api.planSidecars(jobId, algs);
      if (plan.outputs.length === 0) return toast("No successful files to write sidecars for", "info");
      let overwrite = false;
      const conflicts = plan.outputs.filter((o) => o.exists).map((o) => o.path);
      const ow = checkbox(`Replace ${plural(conflicts.length, "existing file")}`, false, (v) => (overwrite = v));
      const ok = await confirmDialog({
        title: "Write sidecar files",
        body: [
          h("p", null, `${plural(plan.outputs.length, "sidecar file")} will be written next to the source files. Source files are never modified.`),
          plan.skipped ? h("p", { class: "muted" }, `${plural(plan.skipped, "file")} without a stable successful digest will be skipped.`) : null,
          pathList(plan.outputs.map((o) => o.path)),
          conflicts.length ? notice("warn", `${plural(conflicts.length, "sidecar")} already exist. Without approval they are left untouched and reported as failed.`) : null,
          conflicts.length ? ow.el : null,
        ],
        confirm: "Write sidecars",
      });
      if (!ok) return;
      const rep = await api.writeSidecars(jobId, algs, overwrite);
      if (rep.failed?.length) {
        await confirmDialog({
          title: "Sidecars partly written",
          body: [h("p", null, `${plural(rep.committed?.length ?? 0, "file")} written; ${plural(rep.failed.length, "file")} not written.`), pathList(rep.failed)],
          confirm: "OK",
        });
      } else toast(`Wrote ${plural(rep.committed?.length ?? 0, "sidecar file")}`, "ok");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  paintQueue();

  const el = h(
    "div",
    { class: "stack" },
    h(
      "section",
      { class: "panel" },
      h("div", { class: "split split-tight" }, drop, h("div", { class: "stack-sm" }, h("div", { class: "row gap" }, addBtn, clearQueueBtn), queueBox)),
    ),
    h("section", { class: "panel" }, picker.el, h("p", { class: "hint" }, "Each file is read once; all selected algorithms consume the same stream. Rates measure effective disk + hash throughput, not pure hash speed.")),
    bar.el,
    resultsPanel,
  );
  if (ctx.algorithms.length === 0) el.prepend(empty("No algorithms available", "The backend did not return the algorithm registry."));

  return {
    id: "files",
    title: "File hashing",
    purpose: "Stream regular files through one or more algorithms. Source files are opened read-only.",
    el,
    actions: startBtn,
    open: () => void add(),
    run: () => void start(),
    focus: () => drop.focus(),
    drop: (ev: DropEvent) => {
      if (ev.dirs.length) toast("Folders go to the Folder workspace; only files were added", "info");
      if (ev.files.length) addPaths(ev.files);
    },
  };
}

function count(k: string, v: string): HTMLElement {
  return h("div", { class: "count" }, h("div", { class: "count-k" }, k), h("div", { class: "count-v mono" }, v));
}
