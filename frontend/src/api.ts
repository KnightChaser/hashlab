// Typed bridge to the Go backend. Calls go through window.go.main.App, which
// the Wails runtime injects; tests replace it with a fake.

export interface Algorithm {
  id: string;
  name: string;
  digestBits: number;
  digestBytes: number;
  family: string;
  legacy: boolean;
  note: string;
  library: string;
}

export interface Digest {
  algorithmId: string;
  name: string;
  bits: number;
  hex: string;
  base64: string;
}

export interface TextHashRequest {
  requestId: number;
  input: string;
  format: "utf8" | "hex" | "base64";
  lineEnding: "asis" | "lf" | "crlf";
  algorithms: string[];
}

export interface TextHashResult {
  requestId: number;
  ok: boolean;
  error: string;
  tooLarge: boolean;
  bytes: string;
  bits: string;
  codePoints: number;
  lines: number;
  encoding: string;
  digests: Digest[];
  elapsedUs: number;
}

export type JobState =
  | "queued"
  | "scanning"
  | "running"
  | "cancelling"
  | "completed"
  | "completed_with_errors"
  | "cancelled"
  | "failed";

export interface Snapshot {
  jobId: string;
  kind: string;
  label: string;
  heavy: boolean;
  seq: number;
  state: JobState;
  phase: string;
  filesDone: number;
  filesTotal: number;
  bytesDone: string;
  bytesTotal: string;
  algBytes: string;
  rateBps: number;
  etaSeconds: number;
  elapsedMs: number;
  current: string;
  message: string;
  error: string;
  counters: Record<string, number>;
  resultCount: number;
  startedAt: string;
}

export interface JobRef {
  jobId: string;
}

export interface ResultsPage<T> {
  jobId: string;
  offset: number;
  total: number;
  rows: T[];
}

export interface FileRow {
  index: number;
  name: string;
  path: string;
  size: string;
  status: string;
  bytesDone: string;
  digests: Digest[];
  error: string;
  elapsedMs: number;
  rateBps: number;
}

export interface PlannedOutput {
  path: string;
  kind: string;
  exists: boolean;
  error: string;
}

export interface SkippedItem {
  rel: string;
  reason: string;
  isError: boolean;
}

export interface FolderScanRequest {
  root: string;
  recursive: boolean;
  includeGlobs: string[];
  excludeGlobs: string[];
  includeExtensions: string[];
  excludeExtensions: string[];
  excludeHidden: boolean;
  excludeSystem: boolean;
  includeChecksumFiles: boolean;
  algorithms: string[];
  outputMode: "consolidated" | "sidecar" | "both" | "report";
  destDir: string;
  workers: number;
}

export interface ScanPlan {
  root: string;
  destDir: string;
  destInsideRoot: boolean;
  files: number;
  totalBytes: string;
  directories: number;
  skippedCount: number;
  skipReasons: Record<string, number>;
  scanErrors: number;
  algorithms: string[];
  outputMode: string;
  outputCount: number;
  outputsPreview: PlannedOutput[];
  conflicts: PlannedOutput[];
  conflictCount: number;
  blocked: string;
}

export interface FolderRow {
  index: number;
  rel: string;
  size: string;
  status: string;
  digests: Digest[];
  error: string;
}

export interface PublishReport {
  published: boolean;
  partial: boolean;
  reason: string;
  committed: string[];
  failed: string[];
  count: number;
}

export interface FolderResult {
  files: number;
  ok: number;
  failed: number;
  changed: number;
  cancelled: number;
  publish: PublishReport;
}

export interface ManifestInfo {
  path: string;
  name: string;
  dir: string;
  size: string;
  detected: Algorithm[];
  candidates: Algorithm[];
  firstDigestHexLen: number;
  error: string;
}

export interface VerifyRequest {
  mode: "file" | "manifest";
  path: string;
  algorithm: string;
  expected: string;
  manifests: { path: string; algorithm: string }[];
  root: string;
  reportExtra: boolean;
}

export interface VerifyRow {
  index: number;
  path: string;
  algorithmId: string;
  status: string;
  expected: string;
  actual: string;
  detail: string;
  manifest: string;
  line: number;
}

export interface VerifyResult {
  aggregate: "PASS" | "FAIL" | "EMPTY" | "CANCELLED";
  counts: Record<string, number>;
  entries: number;
  warnings: string[];
}

export interface CompareResult {
  ok: boolean;
  match: boolean;
  error: string;
  expectedHex: string;
  actualHex: string;
  expectedFormat: string;
  bytes: string;
}

export interface SidecarPlan {
  outputs: PlannedOutput[];
  conflicts: number;
  skipped: number;
}

export interface AvalancheSingleRequest {
  algorithm: string;
  mode: "flip" | "manual";
  inputA: string;
  formatA: "utf8" | "hex";
  inputB: string;
  formatB: "utf8" | "hex";
  byteIndex: number;
  bitIndex: number;
}

export interface AvalancheSingle {
  algorithmId: string;
  digestBits: number;
  inputAHex: string;
  inputBHex: string;
  lenA: number;
  lenB: number;
  inputDistance: number;
  digestA: string;
  digestB: string;
  xor: string;
  distance: number;
  percent: number;
  singleBitTrial: boolean;
}

export interface BatchParams {
  algorithmId: string;
  inputLen: number;
  trials: number;
  seed: string;
  mode: "random" | "fixed-base";
}

export interface BatchResult {
  params: BatchParams;
  prngMethod: string;
  digestBits: number;
  requested: number;
  completed: number;
  partial: boolean;
  mean: number;
  sd: number | null;
  min: number;
  max: number;
  meanPercent: number;
  histogram: number[];
  expected: number[];
  idealMean: number;
  idealSD: number;
  bitFlips: number[];
  bitMeanAbsDeviation: number;
  bitMaxDeviation: number;
  bitMaxDeviationIndex: number;
}

export interface BenchmarkRequest {
  mode: "streaming" | "latency" | "file";
  algorithms: string[];
  blockSize: number;
  messageSize: number;
  durationSec: number;
  repeats: number;
  combined: boolean;
  filePath: string;
}

export interface BenchSample {
  algorithmId: string;
  repeat: number;
  position: number;
  bytes: number;
  ops: number;
  elapsedNs: number;
  bytesPerSec: number;
  nsPerOp: number;
  digest?: string;
}

export interface BenchSummary {
  algorithmId: string;
  name: string;
  samples: number;
  median: number;
  min: number;
  max: number;
  mean: number;
  sd: number;
  metric: "bytes_per_second" | "ns_per_op";
  hashesPerSec?: number;
}

export interface BenchHost {
  cpu: string;
  cpuSource: string;
  os: string;
  arch: string;
  logicalCpus: number;
  goVersion: string;
  buildMode: string;
  libraries: Record<string, string>;
  workers: number;
  notes: string[];
}

export interface BenchResult {
  params: BenchmarkRequest & { fileName: string };
  host: BenchHost;
  orders: string[][];
  samples: BenchSample[];
  summaries: BenchSummary[];
  partial: boolean;
  fileSize?: number;
  startedAt: string;
}

export interface HistorySettings {
  enabled: boolean;
  limit: number;
  storeDigests: boolean;
  storeBasenames: boolean;
}

export interface Settings {
  schemaVersion: number;
  theme: "dark" | "light" | "system";
  uiScale: number;
  uiFont: string;
  digestFont: string;
  hexCase: "lower" | "upper";
  outputFormat: "hex" | "base64";
  defaultAlgorithms: string[];
  liveHash: boolean;
  debounceMs: number;
  workers: number;
  recursiveDefault: boolean;
  excludeHidden: boolean;
  reducedMotion: boolean;
  history: HistorySettings;
}

export interface SettingsInfo {
  settings: Settings;
  defaults: Settings;
  uiFonts: string[];
  digestFonts: string[];
}

export interface HistoryEntry {
  id: string;
  operation: string;
  timestamp: string;
  algorithms: string[] | null;
  counts: Record<string, number> | null;
  durationMs: number;
  outcome: string;
  digests?: string[];
  names?: string[];
}

export interface AppInfo {
  version: string;
  dataDir: string;
  portable: boolean;
  warnings: string[];
  goVersion: string;
  schema: number;
}

export interface DropEvent {
  files: string[];
  dirs: string[];
  other: number;
}

export interface ExportRequest {
  jobId: string;
  format: "csv" | "tsv" | "json";
  raw: boolean;
  onlyFailures: boolean;
}

type Fn = (...args: unknown[]) => Promise<unknown>;

interface Bridge {
  go?: { main?: { App?: Record<string, Fn> } };
  runtime?: {
    EventsOnMultiple(name: string, cb: (...data: unknown[]) => void, max: number): () => void;
    ClipboardSetText(text: string): Promise<boolean>;
    ClipboardGetText(): Promise<string>;
    OnFileDrop?(cb: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void;
  };
}

/** Registers the Wails drop listeners (which also stop the WebView from
 * navigating to dropped files). Paths are delivered by the backend's
 * validated "drop" event, not by this callback. */
export function enableNativeDrop(): boolean {
  const rt = bridge().runtime;
  if (!rt?.OnFileDrop) return false;
  rt.OnFileDrop(() => {}, false);
  return true;
}

function bridge(): Bridge {
  return window as unknown as Bridge;
}

async function call<T>(name: string, ...args: unknown[]): Promise<T> {
  const fn = bridge().go?.main?.App?.[name];
  if (!fn) throw new Error("Backend unavailable (" + name + ")");
  return (await fn(...args)) as T;
}

/** Normalizes rejected bridge calls (Go errors arrive as strings). */
export function errorText(e: unknown): string {
  if (typeof e === "string") return e;
  if (e instanceof Error) return e.message;
  return String(e);
}

export function on<T>(event: string, cb: (data: T) => void): () => void {
  const rt = bridge().runtime;
  if (!rt) return () => {};
  return rt.EventsOnMultiple(event, (d: unknown) => cb(d as T), -1);
}

export async function clipboardSet(text: string): Promise<boolean> {
  const rt = bridge().runtime;
  if (rt) return rt.ClipboardSetText(text);
  await navigator.clipboard.writeText(text);
  return true;
}

export async function clipboardGet(): Promise<string> {
  const rt = bridge().runtime;
  if (rt) return rt.ClipboardGetText();
  return navigator.clipboard.readText();
}

export const api = {
  appInfo: () => call<AppInfo>("GetAppInfo"),
  listAlgorithms: () => call<Algorithm[]>("ListAlgorithms"),
  hashText: (r: TextHashRequest) => call<TextHashResult>("HashText", r),
  verifyText: (r: { input: string; format: string; lineEnding: string; algorithm: string; expected: string }) =>
    call<CompareResult>("VerifyText", r),
  compareDigest: (alg: string, expected: string, actualHex: string) =>
    call<CompareResult>("CompareDigest", alg, expected, actualHex),
  selectFiles: (title: string) => call<string[] | null>("SelectFiles", title),
  selectFile: (title: string) => call<string>("SelectFile", title),
  selectFolder: (title: string) => call<string>("SelectFolder", title),
  selectManifests: () => call<ManifestInfo[] | null>("SelectManifests"),
  inspectManifest: (p: string) => call<ManifestInfo>("InspectManifest", p),
  startFileJob: (paths: string[], algorithms: string[], workers: number) =>
    call<JobRef>("StartFileJob", { paths, algorithms, workers }),
  startFolderScan: (r: FolderScanRequest) => call<JobRef>("StartFolderScan", r),
  startFolderGenerate: (scanJobId: string, overwriteApproved: boolean) =>
    call<JobRef>("StartFolderGenerate", { scanJobId, overwriteApproved }),
  exportPartial: (jobId: string) => call<PublishReport>("ExportPartial", jobId),
  startVerify: (r: VerifyRequest) => call<JobRef>("StartVerify", r),
  avalancheSingle: (r: AvalancheSingleRequest) =>
    call<{ ok: boolean; error: string; result: AvalancheSingle }>("AvalancheSingle", r),
  exportAvalancheSingle: (r: AvalancheSingleRequest) => call<string>("ExportAvalancheSingle", r),
  startAvalancheBatch: (p: BatchParams) => call<JobRef>("StartAvalancheBatch", p),
  startBenchmark: (r: BenchmarkRequest) => call<JobRef>("StartBenchmark", r),
  snapshot: (id: string) => call<Snapshot>("GetJobSnapshot", id),
  listJobs: () => call<Snapshot[]>("ListJobs"),
  page: <T>(id: string, offset: number, limit: number, filter: string) =>
    call<ResultsPage<T>>("GetResultsPage", id, offset, limit, filter),
  result: <T>(id: string) => call<T | null>("GetJobResult", id),
  cancel: (id: string) => call<void>("CancelJob", id),
  clearFinished: (keep: string[]) => call<number>("ClearFinishedJobs", keep),
  planSidecars: (id: string, algs: string[]) => call<SidecarPlan>("PlanSidecars", id, algs),
  writeSidecars: (id: string, algs: string[], overwrite: boolean) =>
    call<PublishReport>("WriteSidecars", id, algs, overwrite),
  exportResults: (r: ExportRequest) => call<string>("ExportResults", r),
  exportTextDigests: (r: TextHashRequest, format: "txt" | "json", upper: boolean, base64: boolean) =>
    call<string>("ExportTextDigests", r, format, upper, base64),
  getSettings: () => call<SettingsInfo>("GetSettings"),
  saveSettings: (s: Settings) => call<Settings>("SaveSettings", s),
  history: () => call<HistoryEntry[] | null>("GetHistory"),
  deleteHistory: (id: string) => call<void>("DeleteHistoryEntry", id),
  clearHistory: () => call<void>("ClearHistory"),
  exportHistory: () => call<string>("ExportHistory"),
};
