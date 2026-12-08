import { describe, expect, it } from "vitest";
import { LatestRequest, type Timer } from "./live";

function fakeTimer(): { timer: Timer; flush(): void; pendingCount(): number } {
  let nextId = 1;
  const tasks = new Map<number, () => void>();
  return {
    timer: {
      set(fn) {
        const id = nextId++;
        tasks.set(id, fn);
        return id;
      },
      clear(handle) {
        tasks.delete(handle as number);
      },
    },
    flush() {
      const list = [...tasks.entries()];
      tasks.clear();
      for (const [, fn] of list) fn();
    },
    pendingCount: () => tasks.size,
  };
}

describe("LatestRequest", () => {
  it("debounces multiple schedule() calls and only runs the latest", async () => {
    const ft = fakeTimer();
    const ran: string[] = [];
    const results: string[] = [];
    const lr = new LatestRequest<string, string>(
      async (req) => {
        ran.push(req);
        return req.toUpperCase();
      },
      { onResult: (res) => results.push(res) },
      180,
      ft.timer,
    );

    lr.schedule("a");
    lr.schedule("ab");
    lr.schedule("abc");
    expect(ft.pendingCount()).toBe(1);
    expect(lr.pending).toBe(true);

    ft.flush();
    await Promise.resolve();
    await Promise.resolve();

    expect(ran).toEqual(["abc"]);
    expect(results).toEqual(["ABC"]);
    expect(lr.pending).toBe(false);
  });

  it("drops slow older responses when a newer request finishes first", async () => {
    const ft = fakeTimer();
    const resolvers = new Map<string, (v: string) => void>();
    const results: string[] = [];
    const lr = new LatestRequest<string, string>(
      (req) => new Promise((resolve) => resolvers.set(req, resolve)),
      { onResult: (res) => results.push(res) },
      180,
      ft.timer,
    );

    lr.now("first");
    lr.now("second");

    resolvers.get("second")?.("SECOND");
    await Promise.resolve();
    resolvers.get("first")?.("FIRST");
    await Promise.resolve();

    expect(results).toEqual(["SECOND"]);
  });

  it("cancel() prevents scheduled or in-flight callbacks", async () => {
    const ft = fakeTimer();
    let resolveInFlight: ((v: string) => void) | undefined;
    const results: string[] = [];
    const errors: unknown[] = [];
    const lr = new LatestRequest<string, string>(
      () => new Promise((resolve) => { resolveInFlight = resolve; }),
      {
        onResult: (r) => results.push(r),
        onError: (e) => errors.push(e),
      },
      180,
      ft.timer,
    );

    lr.schedule("a");
    lr.cancel();
    expect(ft.pendingCount()).toBe(0);

    lr.now("b");
    lr.cancel();
    resolveInFlight!("B");
    await Promise.resolve();
    await Promise.resolve();

    expect(results).toEqual([]);
    expect(errors).toEqual([]);
    expect(lr.pending).toBe(false);
  });
});
