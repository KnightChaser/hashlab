import { afterEach, describe, expect, it, vi } from "vitest";
import type { JobState, Snapshot } from "./api";
import { isTerminal, JobTracker, type JobBackend } from "./jobs";

function snap(overrides: Partial<Snapshot> = {}): Snapshot {
  return {
    jobId: "j1",
    kind: "files",
    label: "Files",
    heavy: true,
    state: "running",
    seq: 1,
    phase: "hashing",
    current: "",
    message: "",
    filesDone: 0,
    filesTotal: 2,
    bytesDone: "0",
    bytesTotal: "100",
    algBytes: "0",
    rateBps: 0,
    etaSeconds: -1,
    elapsedMs: 0,
    error: "",
    counters: {},
    resultCount: 0,
    startedAt: "2026-12-08T00:00:00Z",
    ...overrides,
  };
}

describe("JobTracker", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("identifies terminal states", () => {
    const terminal: JobState[] = ["completed", "completed_with_errors", "cancelled", "failed"];
    const active: JobState[] = ["queued", "scanning", "running", "cancelling"];
    for (const s of terminal) expect(isTerminal(s)).toBe(true);
    for (const s of active) expect(isTerminal(s)).toBe(false);
  });

  it("rejects stale sequences and non-terminal updates after terminal state", () => {
    const backend: JobBackend = {
      subscribe: () => () => {},
      snapshot: async () => snap(),
    };
    const tracker = new JobTracker(backend);

    expect(tracker.ingest(snap({ seq: 2, state: "running" }))).toBe(true);
    expect(tracker.ingest(snap({ seq: 2, state: "running" }))).toBe(false);
    expect(tracker.ingest(snap({ seq: 1, state: "running" }))).toBe(false);
    expect(tracker.ingest(snap({ seq: 3, state: "completed" }))).toBe(true);
    expect(tracker.ingest(snap({ seq: 4, state: "running" }))).toBe(false);
  });

  it("notifies listeners, recovers active jobs, and cleans up on dispose", async () => {
    vi.useFakeTimers();
    let emit: ((s: Snapshot) => void) | undefined;
    const unsub = vi.fn();
    const snapshot = vi.fn(async () => snap({ seq: 5, state: "completed" }));
    const tracker = new JobTracker({
      subscribe: (cb) => {
        emit = cb;
        return unsub;
      },
      snapshot,
    });

    const seen: number[] = [];
    const off = tracker.onAny((s) => seen.push(s.seq));
    tracker.start(500);

    emit!(snap({ seq: 1, state: "running" }));
    expect(seen).toEqual([1]);

    await vi.advanceTimersByTimeAsync(500);
    expect(snapshot).toHaveBeenCalledWith("j1");
    expect(seen).toEqual([1, 5]);

    off();
    tracker.dispose();
    expect(unsub).toHaveBeenCalledTimes(1);
    emit!(snap({ seq: 6, state: "completed" }));
    expect(seen).toEqual([1, 5]);
  });
});
