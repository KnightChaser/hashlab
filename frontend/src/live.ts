// Debounced "latest request wins" runner. Every schedule() or now() call
// invalidates older in-flight requests, so a slow old response can never
// replace a newer one.

export type Timer = {
  set(fn: () => void, ms: number): unknown;
  clear(handle: unknown): void;
};

const defaultTimer: Timer = {
  set: (fn, ms) => setTimeout(fn, ms),
  clear: (h) => clearTimeout(h as ReturnType<typeof setTimeout>),
};

export interface LatestHandlers<Res> {
  onPending?(): void;
  onResult(res: Res, id: number): void;
  onError?(err: unknown, id: number): void;
}

export class LatestRequest<Req, Res> {
  private token = 0;
  private handle: unknown = null;
  private inFlight = 0;

  constructor(
    private readonly run: (req: Req, id: number) => Promise<Res>,
    private readonly handlers: LatestHandlers<Res>,
    public delayMs: number,
    private readonly timer: Timer = defaultTimer,
  ) {}

  /** True while a newer result is still expected. */
  get pending(): boolean {
    return this.handle !== null || this.inFlight > 0;
  }

  get currentId(): number {
    return this.token;
  }

  schedule(req: Req): number {
    const id = this.bump();
    this.handle = this.timer.set(() => {
      this.handle = null;
      void this.fire(req, id);
    }, this.delayMs);
    return id;
  }

  now(req: Req): number {
    const id = this.bump();
    void this.fire(req, id);
    return id;
  }

  /** Drops any scheduled or in-flight request. */
  cancel(): void {
    this.bump();
  }

  private bump(): number {
    if (this.handle !== null) {
      this.timer.clear(this.handle);
      this.handle = null;
    }
    this.token++;
    this.handlers.onPending?.();
    return this.token;
  }

  private async fire(req: Req, id: number): Promise<void> {
    if (id !== this.token) return;
    this.inFlight++;
    try {
      const res = await this.run(req, id);
      if (id === this.token) this.handlers.onResult(res, id);
    } catch (e) {
      if (id === this.token) this.handlers.onError?.(e, id);
    } finally {
      this.inFlight--;
    }
  }
}
