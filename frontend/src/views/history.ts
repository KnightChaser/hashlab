// History workspace: compact table of opt-in local history with filtering,
// paging, per-entry deletion, export and clear-all.

import { api, errorText, type HistoryEntry } from "../api";
import { button, confirmDialog, empty, notice, toast } from "../components";
import type { Ctx, View } from "../context";
import { h, replace, show } from "../dom";
import { duration, groupInt, timestamp } from "../format";

const PAGE = 100;

export function historyView(ctx: Ctx): View {
  let entries: HistoryEntry[] = [];
  let loaded = false;
  let loadError = "";
  let actionError = "";
  let filter = "";
  let page = 0;

  const banner = h("div", { class: "history-banner" });
  const errBox = h("div", { class: "action-error" });
  const body = h("div", { class: "history-body" });
  const filterInput = h("input", { type: "search", placeholder: "Filter by operation, outcome or algorithm", "aria-label": "Filter history", class: "w-lg" });
  filterInput.addEventListener("input", () => {
    filter = filterInput.value.trim().toLowerCase();
    page = 0;
    paint();
  });

  const refresh = button("Refresh", () => void load(), { kind: "ghost" });
  const exportBtn = button("Export", () => void doExport(), { kind: "ghost", title: "Save history as JSON" });
  const clearBtn = button("Clear all", () => void doClear(), { kind: "danger" });
  const actions = h("div", { class: "row" }, refresh, exportBtn, clearBtn);

  function setActionError(msg: string): void {
    actionError = msg;
    paintError();
  }

  function paintError(): void {
    replace(
      errBox,
      actionError
        ? notice("error", h("span", null, actionError), " ", button("Dismiss", () => setActionError(""), { small: true, kind: "ghost" }))
        : null,
    );
    show(errBox, actionError !== "");
  }

  async function load(): Promise<void> {
    try {
      entries = (await api.history()) ?? [];
      loadError = "";
    } catch (e) {
      loadError = errorText(e);
    }
    loaded = true;
    paint();
  }

  async function doExport(): Promise<void> {
    try {
      const path = await api.exportHistory();
      if (path) toast("History exported", "ok");
    } catch (e) {
      setActionError(`Export failed: ${errorText(e)}`);
    }
  }

  async function doClear(): Promise<void> {
    const ok = await confirmDialog({
      title: "Clear all history?",
      body: "All stored history entries will be deleted. This is not secure erasure.",
      confirm: "Clear all",
      danger: true,
    });
    if (!ok) return;
    try {
      await api.clearHistory();
      toast("History cleared", "ok");
    } catch (e) {
      setActionError(`Clear failed: ${errorText(e)}`);
    }
    await load();
  }

  async function del(id: string): Promise<void> {
    try {
      await api.deleteHistory(id);
    } catch (e) {
      setActionError(`Delete failed: ${errorText(e)}`);
    }
    await load();
  }

  function matches(e: HistoryEntry): boolean {
    if (!filter) return true;
    return `${e.operation} ${e.outcome} ${(e.algorithms ?? []).join(" ")}`.toLowerCase().includes(filter);
  }

  function row(e: HistoryEntry): HTMLElement {
    const counts = Object.entries(e.counts ?? {})
      .map(([k, v]) => `${k}: ${groupInt(v)}`)
      .join(" · ");
    const extra: string[] = [];
    if (e.names?.length) extra.push(`Names: ${e.names.join(", ")}`);
    if (e.digests?.length) extra.push(`Digests: ${e.digests.join(", ")}`);
    return h(
      "tr",
      null,
      h("td", null, timestamp(e.timestamp)),
      h(
        "td",
        null,
        e.operation,
        extra.length ? h("div", { class: "muted small mono wrap" }, extra.join(" | ")) : null,
      ),
      h("td", null, e.algorithms?.length ? e.algorithms.join(", ") : "—"),
      h("td", null, counts || "—"),
      h("td", null, duration(e.durationMs)),
      h("td", null, e.outcome),
      h("td", null, button("Delete", () => void del(e.id), { small: true, kind: "ghost", title: "Delete this entry" })),
    );
  }

  function paint(): void {
    const on = ctx.settings.value.history.enabled;
    replace(
      banner,
      on
        ? null
        : notice(
            "info",
            "History is off. Nothing new is recorded. ",
            button("Open Settings", () => ctx.navigate("settings"), { small: true, kind: "ghost" }),
          ),
    );
    paintError();
    clearBtn.disabled = entries.length === 0;
    exportBtn.disabled = entries.length === 0;

    if (!loaded) {
      replace(body, h("p", { class: "muted", role: "status" }, "Loading history…"));
      return;
    }
    if (loadError) {
      replace(body, notice("error", `History could not be loaded: ${loadError}`));
      return;
    }
    const shown = entries.filter(matches).reverse();
    if (shown.length === 0) {
      replace(body, empty(entries.length ? "No entries match the filter" : "No history entries"));
      return;
    }
    const pages = Math.ceil(shown.length / PAGE);
    if (page >= pages) page = pages - 1;
    const start = page * PAGE;
    const slice = shown.slice(start, start + PAGE);
    const prev = button("Previous", () => { page--; paint(); }, { small: true, kind: "ghost", disabled: page === 0 });
    const next = button("Next", () => { page++; paint(); }, { small: true, kind: "ghost", disabled: page >= pages - 1 });
    replace(
      body,
      h(
        "table",
        { class: "table" },
        h(
          "thead",
          null,
          h("tr", null, ...["Time", "Operation", "Algorithms", "Counts", "Duration", "Outcome", ""].map((c) => h("th", { scope: "col" }, c))),
        ),
        h("tbody", null, ...slice.map(row)),
      ),
      h(
        "div",
        { class: "row pager" },
        prev,
        next,
        h("span", { class: "muted" }, `${groupInt(start + 1)}–${groupInt(start + slice.length)} of ${groupInt(shown.length)}`),
      ),
    );
  }

  paint();

  return {
    id: "history",
    title: "History",
    purpose: "Local, opt-in record of past operations.",
    el: h("div", { class: "history-view" }, banner, errBox, h("div", { class: "row" }, filterInput), body),
    actions,
    shown: () => void load(),
  };
}
