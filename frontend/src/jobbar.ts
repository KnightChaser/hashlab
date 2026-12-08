// Progress strip bound to one job: state, counts, bytes, rate, ETA, cancel.

import { api, errorText, type Snapshot } from "./api";
import { button, Progress, statusTag, toast } from "./components";
import { h, replace, show } from "./dom";
import { bytesShort, duration, eta, groupInt, rate, toBig } from "./format";
import { isTerminal, STATE_LABEL, type JobTracker } from "./jobs";

export interface JobBarOpts {
  /** Label for the rate (e.g. "effective disk + hash throughput"). */
  rateLabel?: string;
  /** Unit noun for filesDone/filesTotal. */
  unit?: string;
  showBytes?: boolean;
  showAlgBytes?: boolean;
}

export class JobBar {
  readonly el: HTMLElement;
  private progress = new Progress("Job progress");
  private state: HTMLElement;
  private line: HTMLElement;
  private cancelBtn: HTMLButtonElement;
  private off: (() => void) | null = null;
  private id = "";
  onUpdate: ((s: Snapshot) => void) | null = null;

  constructor(
    private readonly jobs: JobTracker,
    private readonly o: JobBarOpts = {},
  ) {
    this.state = h("span");
    this.line = h("span", { class: "jobbar-line" });
    this.cancelBtn = button("Cancel", () => void this.cancel(), { kind: "danger", small: true, title: "Request cancellation; nothing partial is published" });
    this.el = h(
      "div",
      { class: "jobbar", hidden: true },
      h("div", { class: "jobbar-head" }, this.state, this.line, h("span", { class: "grow" }), this.cancelBtn),
      this.progress.el,
    );
  }

  get jobId(): string {
    return this.id;
  }

  bind(id: string): void {
    this.unbind();
    this.id = id;
    show(this.el, true);
    this.off = this.jobs.watch(id, (s) => this.paint(s));
  }

  unbind(): void {
    this.off?.();
    this.off = null;
  }

  hide(): void {
    this.unbind();
    this.id = "";
    show(this.el, false);
  }

  async cancel(): Promise<void> {
    if (!this.id) return;
    try {
      await api.cancel(this.id);
      toast("Cancellation requested");
    } catch (e) {
      toast(errorText(e), "error");
    }
  }

  private paint(s: Snapshot): void {
    replace(this.state, statusTag(s.state, STATE_LABEL[s.state]));
    const parts: string[] = [];
    if (s.phase) parts.push(s.phase);
    const unit = this.o.unit ?? "files";
    if (s.filesTotal >= 0) parts.push(`${groupInt(s.filesDone)} / ${groupInt(s.filesTotal)} ${unit}`);
    else if (s.filesDone > 0) parts.push(`${groupInt(s.filesDone)} ${unit}`);
    if (this.o.showBytes !== false && toBig(s.bytesDone) > 0n) {
      const total = toBig(s.bytesTotal);
      parts.push(`read ${bytesShort(s.bytesDone)}${total > 0n ? " of " + bytesShort(total) : ""}`);
    }
    if (this.o.showAlgBytes && toBig(s.algBytes) > 0n) parts.push(`algorithm bytes ${bytesShort(s.algBytes)}`);
    if (s.rateBps > 0 && this.o.showBytes !== false) parts.push(`${rate(s.rateBps)} ${this.o.rateLabel ?? "effective"}`);
    parts.push(duration(s.elapsedMs));
    if (!isTerminal(s.state) && this.o.showBytes !== false) parts.push(`ETA ${eta(s.etaSeconds)}`);
    if (s.current && !isTerminal(s.state)) parts.push(s.current);
    if (s.message) parts.push(s.message);
    if (s.error) parts.push(s.error);
    this.line.textContent = parts.join("  ·  ");
    this.line.title = this.line.textContent;
    this.cancelBtn.disabled = isTerminal(s.state) || s.state === "cancelling";
    show(this.cancelBtn, !isTerminal(s.state));
    let frac: number | null = null;
    const bt = toBig(s.bytesTotal);
    if (isTerminal(s.state)) frac = s.state === "completed" || s.state === "completed_with_errors" ? 1 : null;
    else if (bt > 0n && this.o.showBytes !== false) frac = Number(toBig(s.bytesDone)) / Number(bt);
    else if (s.filesTotal > 0) frac = s.filesDone / s.filesTotal;
    this.progress.set(frac);
    if (isTerminal(s.state) && s.state !== "completed" && s.state !== "completed_with_errors") this.progress.set(0);
    this.el.classList.toggle("done", isTerminal(s.state));
    this.onUpdate?.(s);
  }
}
