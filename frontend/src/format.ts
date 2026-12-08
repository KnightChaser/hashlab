// Formatting and validation helpers. Byte counts arrive as decimal strings
// (exact 64-bit values) and are formatted with BigInt where exactness matters.

export function toBig(v: string | number | bigint): bigint {
  if (typeof v === "bigint") return v;
  if (typeof v === "number") return BigInt(Math.trunc(v));
  const t = v.trim();
  if (!/^-?\d+$/.test(t)) return 0n;
  return BigInt(t);
}

/** Groups an integer with thin commas: 1234567 -> "1,234,567". */
export function groupInt(v: string | number | bigint): string {
  const b = toBig(v);
  const neg = b < 0n;
  const digits = (neg ? -b : b).toString();
  const out = digits.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return neg ? "-" + out : out;
}

const IEC = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];

/** Human binary-prefixed size: "1.50 MiB". Exact for values below 1024. */
export function bytesShort(v: string | number | bigint): string {
  const b = toBig(v);
  if (b < 0n) return "unknown";
  if (b < 1024n) return `${b.toString()} B`;
  let unit = 0;
  let n = Number(b);
  while (n >= 1024 && unit < IEC.length - 1) {
    n /= 1024;
    unit++;
  }
  return `${n.toFixed(n >= 100 ? 1 : 2)} ${IEC[unit]}`;
}

/** Size with the exact byte count: "1.50 MiB (1,572,864 B)". */
export function bytesFull(v: string | number | bigint): string {
  const b = toBig(v);
  if (b < 1024n) return bytesShort(b);
  return `${bytesShort(b)} (${groupInt(b)} B)`;
}

export type RateUnit = "MiB/s" | "MB/s";

/** Formats bytes/second in MiB/s (2^20) or MB/s (10^6). */
export function rate(bps: number, unit: RateUnit = "MiB/s"): string {
  if (!Number.isFinite(bps) || bps <= 0) return "—";
  const v = unit === "MiB/s" ? bps / 1048576 : bps / 1e6;
  return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${unit}`;
}

export function gbits(bps: number): string {
  if (!Number.isFinite(bps) || bps <= 0) return "—";
  return `${((bps * 8) / 1e9).toFixed(2)} Gbit/s`;
}

export function duration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return "—";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const s = ms / 1000;
  if (s < 60) return `${s.toFixed(s < 10 ? 2 : 1)} s`;
  const m = Math.floor(s / 60);
  const rs = Math.floor(s % 60);
  if (m < 60) return `${m} min ${String(rs).padStart(2, "0")} s`;
  return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, "0")} min`;
}

export function eta(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return "estimating";
  return duration(sec * 1000);
}

export function nsPerOp(ns: number): string {
  if (!Number.isFinite(ns) || ns <= 0) return "—";
  if (ns < 1000) return `${ns.toFixed(1)} ns/op`;
  if (ns < 1e6) return `${(ns / 1000).toFixed(2)} µs/op`;
  return `${(ns / 1e6).toFixed(2)} ms/op`;
}

export function perSecond(v: number): string {
  if (!Number.isFinite(v) || v <= 0) return "—";
  if (v >= 1e6) return `${(v / 1e6).toFixed(2)} M/s`;
  if (v >= 1e3) return `${(v / 1e3).toFixed(1)} k/s`;
  return `${v.toFixed(0)} /s`;
}

export function percent(v: number, digits = 2): string {
  if (!Number.isFinite(v)) return "—";
  return `${v.toFixed(digits)} %`;
}

export function num(v: number | null | undefined, digits = 3): string {
  if (v === null || v === undefined || !Number.isFinite(v)) return "undefined";
  return Number.isInteger(v) ? groupInt(v) : v.toFixed(digits);
}

export function timestamp(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

/** True if s contains no lone UTF-16 surrogates (would not be valid UTF-8). */
export function isWellFormed(s: string): boolean {
  const f = (s as unknown as { isWellFormed?: () => boolean }).isWellFormed;
  if (typeof f === "function") return f.call(s);
  return !/[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?:^|[^\uD800-\uDBFF])[\uDC00-\uDFFF]/.test(s);
}

/** Index (in UTF-16 units) of the first lone surrogate, or -1. */
export function firstLoneSurrogate(s: string): number {
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c >= 0xd800 && c <= 0xdbff) {
      const n = s.charCodeAt(i + 1);
      if (n >= 0xdc00 && n <= 0xdfff) {
        i++;
        continue;
      }
      return i;
    }
    if (c >= 0xdc00 && c <= 0xdfff) return i;
  }
  return -1;
}

export type DigestView = "lower" | "upper" | "base64";

export function digestText(d: { hex: string; base64: string }, view: DigestView): string {
  if (view === "base64") return d.base64;
  return view === "upper" ? d.hex.toUpperCase() : d.hex.toLowerCase();
}

/** Parses an integer field; returns null if not a whole number in range. */
export function parseIntIn(v: string, lo: number, hi: number): number | null {
  const t = v.trim();
  if (!/^\d+$/.test(t)) return null;
  const n = Number(t);
  if (!Number.isSafeInteger(n) || n < lo || n > hi) return null;
  return n;
}

export function parseFloatIn(v: string, lo: number, hi: number): number | null {
  const t = v.trim();
  if (!/^\d+(\.\d+)?$/.test(t)) return null;
  const n = Number(t);
  if (!Number.isFinite(n) || n < lo || n > hi) return null;
  return n;
}

export function plural(n: number, one: string, many = one + "s"): string {
  return `${groupInt(n)} ${n === 1 ? one : many}`;
}

/** Splits a comma/semicolon/newline separated list, trimming blanks. */
export function splitList(v: string): string[] {
  return v
    .split(/[,;\n]/)
    .map((x) => x.trim())
    .filter((x) => x.length > 0);
}
