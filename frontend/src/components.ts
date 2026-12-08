// Shared UI components. All untrusted strings are rendered as text nodes.

import type { Algorithm, Digest } from "./api";
import { clipboardSet, errorText } from "./api";
import { h, nextId, replace, show, type Child } from "./dom";
import { digestText, groupInt, type DigestView } from "./format";

// ---------- announcements & toasts ----------

let liveRegion: HTMLElement | null = null;
let toastHost: HTMLElement | null = null;

export function mountFeedback(root: HTMLElement): void {
  liveRegion = h("div", { class: "sr-only", "aria-live": "polite", role: "status" });
  toastHost = h("div", { class: "toasts", "aria-hidden": "true" });
  root.append(liveRegion, toastHost);
}

export function announce(msg: string): void {
  if (!liveRegion) return;
  liveRegion.textContent = "";
  // A separate task makes screen readers re-announce identical messages.
  setTimeout(() => {
    if (liveRegion) liveRegion.textContent = msg;
  }, 30);
}

export function toast(msg: string, kind: "info" | "ok" | "error" = "info"): void {
  announce(msg);
  if (!toastHost) return;
  const t = h("div", { class: `toast toast-${kind}` }, msg);
  toastHost.appendChild(t);
  setTimeout(() => t.remove(), kind === "error" ? 6000 : 2600);
}

export async function copyText(text: string, what: string): Promise<void> {
  try {
    await clipboardSet(text);
    toast(`Copied ${what} to the system clipboard`, "ok");
  } catch (e) {
    toast(`Copy failed: ${errorText(e)}`, "error");
  }
}

// ---------- basic controls ----------

export interface ButtonOpts {
  kind?: "primary" | "ghost" | "danger" | "plain";
  title?: string;
  disabled?: boolean;
  small?: boolean;
  kbd?: string;
  type?: "button" | "submit";
}

export function button(label: Child, onClick: (ev: MouseEvent) => void, o: ButtonOpts = {}): HTMLButtonElement {
  const b = h(
    "button",
    {
      type: o.type ?? "button",
      class: `btn btn-${o.kind ?? "plain"}${o.small ? " btn-sm" : ""}`,
      title: o.title,
      disabled: o.disabled,
    },
    label,
    o.kbd ? h("span", { class: "kbd", "aria-hidden": "true" }, o.kbd) : null,
  );
  b.addEventListener("click", (ev) => {
    if (!b.disabled) onClick(ev);
  });
  return b;
}

export function setBusy(b: HTMLButtonElement, busy: boolean): void {
  b.disabled = busy;
  b.classList.toggle("is-busy", busy);
}

export interface Option<T extends string> {
  value: T;
  label: string;
  title?: string;
}

/** Radio-group styled as a segmented control. */
export class Segmented<T extends string> {
  readonly el: HTMLElement;
  private buttons = new Map<T, HTMLButtonElement>();
  private v: T;
  private onChange: ((v: T) => void) | undefined;

  constructor(label: string, options: Option<T>[], value: T, onChange?: (v: T) => void) {
    this.v = value;
    this.onChange = onChange;
    this.el = h("div", { class: "seg", role: "radiogroup", "aria-label": label });
    for (const o of options) {
      const b = h("button", { type: "button", class: "seg-btn", role: "radio", title: o.title }, o.label);
      b.addEventListener("click", () => this.set(o.value, true));
      b.addEventListener("keydown", (e) => this.key(e, o.value, options));
      this.buttons.set(o.value, b);
      this.el.appendChild(b);
    }
    this.paint();
  }

  get value(): T {
    return this.v;
  }

  set(v: T, emit = false): void {
    if (!this.buttons.has(v)) return;
    const changed = v !== this.v;
    this.v = v;
    this.paint();
    if (emit && changed) this.onChange?.(v);
  }

  disable(v: T, disabled: boolean): void {
    const b = this.buttons.get(v);
    if (b) b.disabled = disabled;
  }

  private key(e: KeyboardEvent, cur: T, options: Option<T>[]): void {
    if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
    e.preventDefault();
    const i = options.findIndex((o) => o.value === cur);
    const n = options[(i + (e.key === "ArrowRight" ? 1 : options.length - 1)) % options.length];
    if (n) {
      this.set(n.value, true);
      this.buttons.get(n.value)?.focus();
    }
  }

  private paint(): void {
    for (const [v, b] of this.buttons) {
      const on = v === this.v;
      b.setAttribute("aria-checked", String(on));
      b.tabIndex = on ? 0 : -1;
      b.classList.toggle("on", on);
    }
  }
}

export function checkbox(label: string, checked: boolean, onChange: (v: boolean) => void, title?: string): {
  el: HTMLLabelElement;
  input: HTMLInputElement;
} {
  const input = h("input", { type: "checkbox", checked });
  input.addEventListener("change", () => onChange(input.checked));
  const el = h("label", { class: "check", title }, input, h("span", null, label));
  return { el, input };
}

export function select<T extends string>(
  label: string,
  options: Option<T>[],
  value: T,
  onChange: (v: T) => void,
): { el: HTMLElement; input: HTMLSelectElement } {
  const id = nextId("sel");
  const input = h("select", { id });
  for (const o of options) {
    const opt = h("option", { value: o.value }, o.label);
    if (o.value === value) opt.selected = true;
    input.appendChild(opt);
  }
  input.addEventListener("change", () => onChange(input.value as T));
  return { el: h("div", { class: "field" }, h("label", { for: id, class: "label" }, label), input), input };
}

export function textField(
  label: string,
  value: string,
  onInput: (v: string) => void,
  o: { placeholder?: string; mono?: boolean; hint?: string; width?: string; inputmode?: string } = {},
): { el: HTMLElement; input: HTMLInputElement; setError(msg: string): void } {
  const id = nextId("in");
  const err = h("div", { class: "field-error", id: id + "-err", hidden: true });
  const input = h("input", {
    id,
    type: "text",
    value,
    placeholder: o.placeholder,
    class: o.mono ? "mono" : undefined,
    spellcheck: "false",
    autocomplete: "off",
    inputmode: o.inputmode,
    "aria-describedby": id + "-err",
  });
  if (o.width) input.classList.add(`w-${o.width}`);
  input.addEventListener("input", () => onInput(input.value));
  const el = h(
    "div",
    { class: "field" },
    h("label", { for: id, class: "label" }, label),
    input,
    o.hint ? h("div", { class: "hint" }, o.hint) : null,
    err,
  );
  return {
    el,
    input,
    setError(msg: string) {
      err.textContent = msg;
      show(err, msg !== "");
      input.setAttribute("aria-invalid", String(msg !== ""));
    },
  };
}

export function panel(title: string, ...children: (Child | Child[])[]): HTMLElement {
  return h("section", { class: "panel" }, h("h2", { class: "panel-title" }, title), ...children);
}

export function kv(rows: [string, Child][]): HTMLElement {
  return h(
    "dl",
    { class: "kv" },
    rows.flatMap(([k, v]) => [h("dt", null, k), h("dd", null, v)]),
  );
}

export function empty(title: string, detail?: string, ...actions: Child[]): HTMLElement {
  return h("div", { class: "empty" }, h("div", { class: "empty-title" }, title), detail ? h("p", null, detail) : null, actions.length ? h("div", { class: "row" }, actions) : null);
}

export function notice(kind: "info" | "warn" | "error" | "ok", ...children: Child[]): HTMLElement {
  return h("div", { class: `notice notice-${kind}`, role: kind === "error" ? "alert" : undefined }, ...children);
}

const STATUS_CLASS: Record<string, string> = {
  ok: "ok",
  MATCH: "ok",
  PASS: "ok",
  completed: "ok",
  hashing: "run",
  running: "run",
  scanning: "run",
  queued: "idle",
  cancelling: "warn",
  cancelled: "warn",
  CANCELLED: "warn",
  SKIPPED: "warn",
  EXTRA: "warn",
  EMPTY: "warn",
  completed_with_errors: "warn",
  changed: "err",
  failed: "err",
  MISMATCH: "err",
  MISSING: "err",
  UNREADABLE: "err",
  CHANGED_DURING_READ: "err",
  INVALID_ENTRY: "err",
  FAIL: "err",
};

const STATUS_GLYPH: Record<string, string> = { ok: "■", run: "▶", idle: "□", warn: "▲", err: "✕" };

/** Status tag with a shape glyph so meaning never depends on color alone. */
export function statusTag(status: string, label?: string): HTMLElement {
  const c = STATUS_CLASS[status] ?? "idle";
  return h(
    "span",
    { class: `tag tag-${c}` },
    h("span", { class: "tag-glyph", "aria-hidden": "true" }, STATUS_GLYPH[c] ?? "□"),
    label ?? status.replace(/_/g, " "),
  );
}

// ---------- progress ----------

export class Progress {
  readonly el: HTMLElement;
  private bar: HTMLElement;

  constructor(label: string) {
    this.bar = h("div", { class: "progress-bar" });
    this.el = h("div", { class: "progress", role: "progressbar", "aria-label": label, "aria-valuemin": "0", "aria-valuemax": "100" }, this.bar);
  }

  /** fraction in [0,1], or null for an honest indeterminate state. */
  set(fraction: number | null): void {
    if (fraction === null || !Number.isFinite(fraction)) {
      this.el.classList.add("indeterminate");
      this.el.removeAttribute("aria-valuenow");
      this.bar.style.width = "";
      return;
    }
    const p = Math.max(0, Math.min(1, fraction)) * 100;
    this.el.classList.remove("indeterminate");
    this.el.setAttribute("aria-valuenow", p.toFixed(0));
    this.bar.style.width = `${p}%`;
  }
}

// ---------- algorithms ----------

export class AlgorithmPicker {
  readonly el: HTMLElement;
  private chosen: Set<string>;
  private inputs = new Map<string, HTMLInputElement>();

  constructor(
    private readonly algs: Algorithm[],
    initial: string[],
    private readonly onChange: (ids: string[]) => void,
    o: { label?: string; single?: boolean } = {},
  ) {
    this.chosen = new Set(initial.filter((id) => algs.some((a) => a.id === id)));
    const groupName = nextId("alg");
    const families = new Map<string, Algorithm[]>();
    for (const a of algs) {
      const f = families.get(a.family) ?? [];
      f.push(a);
      families.set(a.family, f);
    }
    this.el = h("fieldset", { class: "algs" }, h("legend", { class: "label" }, o.label ?? "Algorithms"));
    for (const [fam, list] of families) {
      const group = h("div", { class: "alg-family" }, h("span", { class: "alg-family-name" }, fam));
      for (const a of list) {
        const input = h("input", { type: o.single ? "radio" : "checkbox", name: groupName, value: a.id });
        input.checked = this.chosen.has(a.id);
        input.addEventListener("change", () => {
          if (o.single) this.chosen = new Set([a.id]);
          else if (input.checked) this.chosen.add(a.id);
          else this.chosen.delete(a.id);
          this.onChange(this.selected);
        });
        this.inputs.set(a.id, input);
        group.appendChild(
          h(
            "label",
            { class: "chip" + (a.legacy ? " chip-legacy" : ""), title: `${a.name} — ${a.digestBits}-bit digest${a.note ? ". " + a.note : ""}` },
            input,
            h("span", null, a.name),
            a.legacy ? h("span", { class: "chip-note" }, "legacy") : null,
          ),
        );
      }
      this.el.appendChild(group);
    }
  }

  /** Selected IDs in registry order. */
  get selected(): string[] {
    return this.algs.filter((a) => this.chosen.has(a.id)).map((a) => a.id);
  }

  set(ids: string[]): void {
    this.chosen = new Set(ids);
    for (const [id, i] of this.inputs) i.checked = this.chosen.has(id);
  }
}

export function algorithmSelect(
  algs: Algorithm[],
  label: string,
  value: string,
  onChange: (id: string) => void,
  o: { placeholder?: string; only?: string[] } = {},
): { el: HTMLElement; input: HTMLSelectElement } {
  const list = o.only ? algs.filter((a) => o.only!.includes(a.id)) : algs;
  const opts: Option<string>[] = [];
  if (o.placeholder) opts.push({ value: "", label: o.placeholder });
  for (const a of list) opts.push({ value: a.id, label: `${a.name} (${a.digestBits}-bit)${a.legacy ? " — legacy" : ""}` });
  return select(label, opts, value, onChange);
}

// ---------- digests ----------

export class DigestCard {
  readonly el: HTMLElement;
  private value: HTMLElement;
  private copyBtn: HTMLButtonElement;
  private d: Digest;

  constructor(d: Digest, private view: DigestView, legacy: boolean) {
    this.d = d;
    this.value = h("div", { class: "digest-value mono", tabindex: "0", "aria-label": `${d.name} digest` });
    this.copyBtn = button("Copy", () => void copyText(this.text, d.name), { small: true, kind: "ghost", title: `Copy the full ${d.name} value` });
    this.el = h(
      "article",
      { class: "digest" },
      h(
        "header",
        { class: "digest-head" },
        h("span", { class: "digest-name" }, d.name),
        h("span", { class: "digest-bits" }, `${d.bits}-bit`),
        legacy ? h("span", { class: "tag tag-warn", title: "Not collision resistant; use only for legacy compatibility" }, "LEGACY") : null,
        h("span", { class: "grow" }),
        this.copyBtn,
      ),
      this.value,
    );
    this.render();
  }

  get text(): string {
    return digestText(this.d, this.view);
  }

  setView(v: DigestView): void {
    this.view = v;
    this.render();
  }

  setStale(stale: boolean): void {
    this.el.classList.toggle("stale", stale);
    this.copyBtn.disabled = stale;
    this.copyBtn.title = stale ? "Result is out of date; wait for the update" : `Copy the full ${this.d.name} value`;
  }

  private render(): void {
    this.value.textContent = this.text;
  }
}

/** Labelled plain-text block of digests: "SHA-256  <value>". */
export function digestsAsText(ds: Digest[], view: DigestView): string {
  const w = Math.max(0, ...ds.map((d) => d.name.length));
  return ds.map((d) => `${d.name.padEnd(w)}  ${digestText(d, view)}`).join("\n") + (ds.length ? "\n" : "");
}

// ---------- paged table ----------

export interface Column<T> {
  key: string;
  label: string;
  cls?: string;
  render(row: T): Child | Child[];
  title?(row: T): string;
}

export interface PageResult<T> {
  rows: T[];
  total: number;
}

export class PagedTable<T> {
  readonly el: HTMLElement;
  private body: HTMLTableSectionElement;
  private info: HTMLElement;
  private prev: HTMLButtonElement;
  private next: HTMLButtonElement;
  private offset = 0;
  private total = 0;
  private filter = "";
  private loading = false;
  private again = false;
  private token = 0;
  private expanded = new Set<number>();
  emptyText = "No rows.";

  constructor(
    private readonly columns: Column<T>[],
    private readonly fetch: (offset: number, limit: number, filter: string) => Promise<PageResult<T>>,
    private readonly o: { limit?: number; label: string; rowKey?(r: T): number; detail?(r: T): HTMLElement | null } = { label: "Results" },
  ) {
    this.body = h("tbody");
    this.info = h("span", { class: "muted" });
    this.prev = button("Previous", () => this.go(-1), { small: true });
    this.next = button("Next", () => this.go(1), { small: true });
    const head = h(
      "thead",
      null,
      h("tr", null, o.detail ? h("th", { class: "col-x" }, h("span", { class: "sr-only" }, "Details")) : null, columns.map((c) => h("th", { class: c.cls, scope: "col" }, c.label))),
    );
    this.el = h(
      "div",
      { class: "table-wrap" },
      h("div", { class: "table-scroll" }, h("table", { class: "grid", "aria-label": o.label }, head, this.body)),
      h("div", { class: "pager" }, this.info, h("span", { class: "grow" }), this.prev, this.next),
    );
  }

  get limit(): number {
    return this.o.limit ?? 100;
  }

  setFilter(f: string): void {
    this.filter = f;
    this.offset = 0;
    void this.reload();
  }

  reset(): void {
    this.offset = 0;
    this.total = 0;
    this.expanded.clear();
    this.token++;
    replace(this.body);
    this.paintInfo();
  }

  /** Reloads the current page; overlapping calls coalesce. */
  async reload(): Promise<void> {
    if (this.loading) {
      this.again = true;
      return;
    }
    this.loading = true;
    const tok = this.token;
    try {
      do {
        this.again = false;
        const res = await this.fetch(this.offset, this.limit, this.filter);
        if (tok !== this.token) return;
        this.total = res.total;
        if (this.offset > 0 && this.offset >= res.total) {
          this.offset = Math.max(0, Math.floor((res.total - 1) / this.limit) * this.limit);
          this.again = true;
          continue;
        }
        this.paint(res.rows);
      } while (this.again);
    } catch (e) {
      if (tok === this.token) replace(this.body, h("tr", null, h("td", { colspan: String(this.columns.length + 1), class: "error-text" }, errorText(e))));
    } finally {
      this.loading = false;
    }
  }

  private go(dir: number): void {
    const n = this.offset + dir * this.limit;
    if (n < 0 || n >= this.total) return;
    this.offset = n;
    void this.reload();
  }

  private paint(rows: T[]): void {
    const frag: Node[] = [];
    if (rows.length === 0) {
      frag.push(h("tr", null, h("td", { colspan: String(this.columns.length + 1), class: "muted empty-row" }, this.emptyText)));
    }
    rows.forEach((r, i) => {
      const key = this.o.rowKey ? this.o.rowKey(r) : this.offset + i;
      const tr = h("tr", null);
      if (this.o.detail) {
        const open = this.expanded.has(key);
        const t = h("button", { type: "button", class: "twisty", "aria-expanded": String(open), title: open ? "Hide details" : "Show details" }, open ? "−" : "+");
        t.addEventListener("click", () => {
          if (this.expanded.has(key)) this.expanded.delete(key);
          else this.expanded.add(key);
          this.paint(rows);
        });
        tr.appendChild(h("td", { class: "col-x" }, t));
      }
      for (const c of this.columns) tr.appendChild(h("td", { class: c.cls, title: c.title?.(r) }, c.render(r)));
      frag.push(tr);
      if (this.o.detail && this.expanded.has(key)) {
        const d = this.o.detail(r);
        if (d) frag.push(h("tr", { class: "detail-row" }, h("td", { colspan: String(this.columns.length + 1) }, d)));
      }
    });
    replace(this.body, frag);
    this.paintInfo();
  }

  private paintInfo(): void {
    const from = this.total === 0 ? 0 : this.offset + 1;
    const to = Math.min(this.total, this.offset + this.limit);
    this.info.textContent = this.total === 0 ? "0 rows" : `${groupInt(from)}–${groupInt(to)} of ${groupInt(this.total)}`;
    this.prev.disabled = this.offset === 0;
    this.next.disabled = this.offset + this.limit >= this.total;
  }
}

// ---------- modal ----------

export interface ConfirmOpts {
  title: string;
  body: Child | Child[];
  confirm: string;
  cancel?: string;
  danger?: boolean;
}

/** Modal confirmation. Esc or Cancel resolves false; focus returns to the opener. */
export async function confirmDialog(o: ConfirmOpts): Promise<boolean> {
  const r = await chooseDialog(o.title, o.body, [{ value: "ok", label: o.confirm, kind: o.danger ? "danger" : "primary" }], o.cancel, o.danger);
  return r === "ok";
}

export interface Choice<T extends string> {
  value: T;
  label: string;
  kind?: ButtonOpts["kind"];
}

/** Modal with several actions. Esc or Cancel resolves null. */
export function chooseDialog<T extends string>(
  title: string,
  body: Child | Child[],
  choices: Choice<T>[],
  cancelLabel = "Cancel",
  focusCancel = false,
): Promise<T | null> {
  return new Promise((resolve) => {
    const opener = document.activeElement as HTMLElement | null;
    const titleId = nextId("dlg");
    let done = false;
    const finish = (v: T | null) => {
      if (done) return;
      done = true;
      overlay.remove();
      document.removeEventListener("keydown", onKey, true);
      opener?.focus?.();
      resolve(v);
    };
    const cancelBtn = button(cancelLabel, () => finish(null), { kind: "ghost" });
    const btns = choices.map((c) => button(c.label, () => finish(c.value), { kind: c.kind ?? "plain" }));
    const box = h(
      "div",
      { class: "dialog", role: "dialog", "aria-modal": "true", "aria-labelledby": titleId },
      h("h2", { id: titleId, class: "dialog-title" }, title),
      h("div", { class: "dialog-body" }, body),
      h("div", { class: "dialog-actions" }, cancelBtn, btns),
    );
    const overlay = h("div", { class: "overlay" }, box);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        finish(null);
      } else if (e.key === "Tab") {
        const f = [...box.querySelectorAll<HTMLElement>("button, input, select, textarea, [tabindex]")].filter((x) => !x.hasAttribute("disabled"));
        if (f.length === 0) return;
        const first = f[0]!;
        const last = f[f.length - 1]!;
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    };
    document.addEventListener("keydown", onKey, true);
    document.body.appendChild(overlay);
    (focusCancel || btns.length === 0 ? cancelBtn : btns[btns.length - 1]!).focus();
  });
}

export function pathList(paths: string[], max = 12): HTMLElement {
  const shown = paths.slice(0, max);
  return h(
    "div",
    { class: "pathlist" },
    h("ul", { class: "mono" }, shown.map((p) => h("li", null, p))),
    paths.length > max ? h("div", { class: "muted" }, `… and ${groupInt(paths.length - max)} more`) : null,
  );
}
