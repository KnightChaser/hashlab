// Shared application context handed to every workspace view.

import type { Algorithm, AppInfo, DropEvent } from "./api";
import type { JobTracker } from "./jobs";
import type { SettingsStore } from "./settings";

export type ViewId = "text" | "files" | "folder" | "verify" | "avalanche" | "benchmark" | "history" | "settings";

export interface Ctx {
  algorithms: Algorithm[];
  info: AppInfo;
  jobs: JobTracker;
  settings: SettingsStore;
  navigate(id: ViewId): void;
  alg(id: string): Algorithm | undefined;
  /** Marks the job currently displayed in a view slot; finished jobs that
   * are not pinned anywhere are released by prune(). */
  pin(slot: string, jobId: string): void;
  prune(): Promise<void>;
}

export interface View {
  id: ViewId;
  title: string;
  purpose: string;
  el: HTMLElement;
  /** Contextual header action(s). */
  actions?: HTMLElement;
  shown?(): void;
  hidden?(): void;
  /** Native OS file drop routed to the visible view. */
  drop?(ev: DropEvent): void;
  /** Ctrl+O */
  open?(): void;
  /** Ctrl+L */
  focus?(): void;
  /** Ctrl+Enter */
  run?(): void;
}
