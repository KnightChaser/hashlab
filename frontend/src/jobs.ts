// Client-side job tracker. Snapshots arrive through the "job" event; a
// periodic snapshot poll recovers from missed or reordered events. Older
// sequence numbers never replace newer state.

import type { JobState, Snapshot } from "./api";

export const TERMINAL: ReadonlySet<JobState> = new Set<JobState>([
  "completed",
  "completed_with_errors",
  "cancelled",
  "failed",
]);

export function isTerminal(state: JobState): boolean {
  return TERMINAL.has(state);
}

export const STATE_LABEL: Record<JobState, string> = {
  queued: "Queued",
  scanning: "Scanning",
  running: "Running",
  cancelling: "Cancelling",
  completed: "Completed",
  completed_with_errors: "Completed with errors",
  cancelled: "Cancelled",
  failed: "Failed",
};

type Listener = (s: Snapshot) => void;

export interface JobBackend {
  subscribe(cb: (s: Snapshot) => void): () => void;
  snapshot(id: string): Promise<Snapshot>;
}

export class JobTracker {
  private snaps = new Map<string, Snapshot>();
  private perJob = new Map<string, Set<Listener>>();
  private all = new Set<Listener>();
  private unsub: (() => void) | null = null;
  private poll: ReturnType<typeof setInterval> | null = null;

  constructor(private readonly backend: JobBackend) {}

  start(pollMs = 1000): void {
    if (this.unsub) return;
    this.unsub = this.backend.subscribe((s) => this.ingest(s));
    this.poll = setInterval(() => void this.recover(), pollMs);
  }

  dispose(): void {
    this.unsub?.();
    this.unsub = null;
    if (this.poll !== null) clearInterval(this.poll);
    this.poll = null;
    this.perJob.clear();
    this.all.clear();
  }

  /** Applies a snapshot; returns false if it was stale. */
  ingest(s: Snapshot): boolean {
    const cur = this.snaps.get(s.jobId);
    if (cur && cur.seq >= s.seq) return false;
    if (cur && isTerminal(cur.state) && !isTerminal(s.state)) return false;
    this.snaps.set(s.jobId, s);
    this.perJob.get(s.jobId)?.forEach((l) => l(s));
    this.all.forEach((l) => l(s));
    return true;
  }

  get(id: string): Snapshot | undefined {
    return this.snaps.get(id);
  }

  /** Most recently started non-terminal heavy job. */
  activeHeavy(): Snapshot | undefined {
    let best: Snapshot | undefined;
    for (const s of this.snaps.values()) {
      if (s.heavy && !isTerminal(s.state) && (!best || s.startedAt > best.startedAt)) best = s;
    }
    return best;
  }

  activeCount(): number {
    let n = 0;
    for (const s of this.snaps.values()) if (!isTerminal(s.state)) n++;
    return n;
  }

  watch(id: string, cb: Listener): () => void {
    let set = this.perJob.get(id);
    if (!set) {
      set = new Set();
      this.perJob.set(id, set);
    }
    set.add(cb);
    const cur = this.snaps.get(id);
    if (cur) cb(cur);
    else void this.refresh(id);
    return () => {
      const s = this.perJob.get(id);
      s?.delete(cb);
      if (s && s.size === 0) this.perJob.delete(id);
    };
  }

  onAny(cb: Listener): () => void {
    this.all.add(cb);
    return () => this.all.delete(cb);
  }

  listenerCount(): number {
    let n = this.all.size;
    for (const s of this.perJob.values()) n += s.size;
    return n;
  }

  async refresh(id: string): Promise<Snapshot | undefined> {
    try {
      const s = await this.backend.snapshot(id);
      this.ingest(s);
      return this.snaps.get(id);
    } catch {
      return undefined;
    }
  }

  forget(id: string): void {
    this.snaps.delete(id);
  }

  private async recover(): Promise<void> {
    const ids = [...this.snaps.values()].filter((s) => !isTerminal(s.state)).map((s) => s.jobId);
    await Promise.all(ids.map((id) => this.refresh(id)));
  }
}

/** Resolves when the job reaches a terminal state. */
export function untilDone(t: JobTracker, id: string): Promise<Snapshot> {
  return new Promise((resolve) => {
    let off: (() => void) | null = null;
    let done = false;
    off = t.watch(id, (s) => {
      if (!done && isTerminal(s.state)) {
        done = true;
        queueMicrotask(() => off?.());
        resolve(s);
      }
    });
  });
}
