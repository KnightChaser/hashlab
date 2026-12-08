// Application shell: sidebar navigation, workspace header, status bar,
// keyboard shortcuts and drop routing. Views are created once and kept
// alive so in-session state survives navigation.

import { api, errorText, on, type DropEvent, type Snapshot } from "./api";
import { button, toast } from "./components";
import type { Ctx, View, ViewId } from "./context";
import { h, replace, show } from "./dom";
import { groupInt } from "./format";
import { icon, logomark } from "./icons";
import { isTerminal, STATE_LABEL } from "./jobs";

export const NAV: { id: ViewId; label: string }[] = [
  { id: "text", label: "Text" },
  { id: "files", label: "Files" },
  { id: "folder", label: "Folder" },
  { id: "verify", label: "Verify" },
  { id: "avalanche", label: "Avalanche" },
  { id: "benchmark", label: "Benchmark" },
  { id: "history", label: "History" },
  { id: "settings", label: "Settings" },
];

export class Shell {
  readonly el: HTMLElement;
  private views = new Map<ViewId, View>();
  private navButtons = new Map<ViewId, HTMLButtonElement>();
  private main: HTMLElement;
  private title: HTMLElement;
  private purpose: HTMLElement;
  private actions: HTMLElement;
  private statusJob: HTMLElement;
  private statusCounts: HTMLElement;
  private statusCancel: HTMLButtonElement;
  private current: ViewId | null = null;
  private offs: (() => void)[] = [];

  constructor(
    private readonly ctx: Ctx,
    factories: Record<ViewId, (ctx: Ctx) => View>,
  ) {
    const nav = h("nav", { class: "nav", "aria-label": "Workspaces" });
    NAV.forEach((n, i) => {
      const b = h(
        "button",
        { type: "button", class: "nav-item", title: `${n.label} (Alt+${i + 1})` },
        h("span", { class: "nav-num" }, String(i + 1).padStart(2, "0")),
        icon(n.id),
        h("span", { class: "nav-label" }, n.label),
      );
      b.addEventListener("click", () => this.go(n.id));
      this.navButtons.set(n.id, b);
      nav.appendChild(b);
    });

    this.title = h("h1", { class: "ws-title" });
    this.purpose = h("p", { class: "ws-purpose" });
    this.actions = h("div", { class: "ws-actions" });
    this.main = h("main", { class: "workspace", id: "workspace", tabindex: "-1" });

    this.statusJob = h("span", { class: "status-job" }, "READY");
    this.statusCounts = h("span", { class: "status-counts muted" });
    this.statusCancel = button("Cancel job", () => void this.cancelActive(), { small: true, kind: "ghost" });
    show(this.statusCancel, false);

    this.el = h(
      "div",
      { class: "shell" },
      h(
        "header",
        { class: "topbar" },
        h("div", { class: "brand" }, logomark(20), h("span", { class: "brand-name" }, "HASHLAB"), h("span", { class: "brand-sep" }, "/"), h("span", { class: "brand-sub" }, "CRYPTOGRAPHIC WORKBENCH")),
        h("span", { class: "grow" }),
        h("span", { class: "version mono" }, `v${ctx.info.version}${ctx.info.portable ? " · portable" : ""}`),
      ),
      h("aside", { class: "sidebar" }, nav),
      h(
        "div",
        { class: "content" },
        h("div", { class: "ws-header" }, h("div", { class: "ws-heading" }, this.title, this.purpose), this.actions),
        this.main,
      ),
      h(
        "footer",
        { class: "statusbar" },
        h("span", { class: "badge-local", title: "All processing happens on this computer. HashLab makes no network requests." }, "LOCAL PROCESSING / OFFLINE"),
        this.statusCounts,
        h("span", { class: "grow" }),
        this.statusJob,
        this.statusCancel,
      ),
    );

    for (const n of NAV) {
      const v = factories[n.id](ctx);
      v.el.classList.add("view");
      show(v.el, false);
      this.views.set(n.id, v);
      this.main.appendChild(v.el);
    }

    this.offs.push(ctx.jobs.onAny((s) => this.paintStatus(s)));
    this.offs.push(on<DropEvent>("drop", (ev) => this.drop(ev)));
    const onKey = (e: KeyboardEvent) => this.key(e);
    document.addEventListener("keydown", onKey);
    this.offs.push(() => document.removeEventListener("keydown", onKey));
  }

  view(id: ViewId): View | undefined {
    return this.views.get(id);
  }

  go(id: ViewId): void {
    if (this.current === id) return;
    const prev = this.current ? this.views.get(this.current) : undefined;
    if (prev) {
      show(prev.el, false);
      prev.hidden?.();
    }
    const v = this.views.get(id);
    if (!v) return;
    this.current = id;
    for (const [nid, b] of this.navButtons) {
      b.classList.toggle("on", nid === id);
      if (nid === id) b.setAttribute("aria-current", "page");
      else b.removeAttribute("aria-current");
    }
    this.title.textContent = v.title;
    this.purpose.textContent = v.purpose;
    replace(this.actions, v.actions ?? null);
    show(v.el, true);
    this.main.scrollTop = 0;
    v.shown?.();
  }

  get currentId(): ViewId | null {
    return this.current;
  }

  dispose(): void {
    this.offs.forEach((f) => f());
    this.offs = [];
  }

  private drop(ev: DropEvent): void {
    const v = this.current ? this.views.get(this.current) : undefined;
    if (ev.other > 0) toast(`${groupInt(ev.other)} dropped item(s) ignored: links, devices and unsupported paths are not accepted`, "error");
    if (!v?.drop) {
      if (ev.files.length || ev.dirs.length) toast("Dropping is supported in Files, Folder, Verify and Benchmark", "info");
      return;
    }
    v.drop(ev);
  }

  private key(e: KeyboardEvent): void {
    if (document.querySelector(".overlay")) return;
    const v = this.current ? this.views.get(this.current) : undefined;
    if (e.altKey && !e.ctrlKey && /^[1-8]$/.test(e.key)) {
      const n = NAV[Number(e.key) - 1];
      if (n) {
        e.preventDefault();
        this.go(n.id);
      }
      return;
    }
    if (!e.ctrlKey || e.altKey || e.shiftKey) return;
    const k = e.key.toLowerCase();
    if (k === "o" && v?.open) {
      e.preventDefault();
      v.open();
    } else if (k === "l" && v?.focus) {
      e.preventDefault();
      v.focus();
    } else if (e.key === "Enter" && v?.run) {
      e.preventDefault();
      v.run();
    }
  }

  private paintStatus(_s: Snapshot): void {
    const a = this.ctx.jobs.activeHeavy();
    if (a && !isTerminal(a.state)) {
      const pct = a.filesTotal > 0 ? ` ${Math.floor((100 * a.filesDone) / a.filesTotal)} %` : "";
      this.statusJob.textContent = `${STATE_LABEL[a.state].toUpperCase()}: ${a.label}${pct}`;
      this.statusJob.title = this.statusJob.textContent;
      this.statusJob.classList.add("active");
      show(this.statusCancel, true);
      this.statusCancel.disabled = a.state === "cancelling";
    } else {
      this.statusJob.textContent = "READY";
      this.statusJob.title = "";
      this.statusJob.classList.remove("active");
      show(this.statusCancel, false);
    }
    const n = this.ctx.jobs.activeCount();
    this.statusCounts.textContent = n ? `${n} active job${n === 1 ? "" : "s"}` : "";
  }

  private async cancelActive(): Promise<void> {
    const a = this.ctx.jobs.activeHeavy();
    if (!a) return;
    try {
      await api.cancel(a.jobId);
      toast("Cancellation requested");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }
}
