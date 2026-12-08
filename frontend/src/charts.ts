// SVG visualizations: bit grids, histogram with binomial reference,
// per-bit frequencies and ranked horizontal bars. All local SVG, no library.

import { s } from "./dom";

// ---------- bit grid ----------

export interface BitGridOpts {
  kind: "value" | "xor";
  label: string;
  bytesPerRow?: number;
  onPick?(bit: number): void;
}

/** One cell per bit, MSB first within each byte. Bit index k counts from
 * the most significant bit of byte 0 (k = byte*8 + positionFromMsb). */
export class BitGrid {
  readonly el: SVGSVGElement;
  private cells: SVGRectElement[] = [];
  private selected = -1;

  constructor(private readonly o: BitGridOpts) {
    this.el = s("svg", { class: "bitgrid", role: "img", "aria-label": o.label });
  }

  render(hex: string): void {
    while (this.el.firstChild) this.el.removeChild(this.el.firstChild);
    this.cells = [];
    const bytes = hexBytes(hex);
    const per = this.o.bytesPerRow ?? 8;
    const cell = 9;
    const gap = 2;
    const byteGap = 6;
    const byteW = 8 * cell + 7 * gap;
    const rows = Math.ceil(bytes.length / per);
    const w = per * byteW + (per - 1) * byteGap;
    const hgt = rows * (cell + gap * 2) - gap;
    this.el.setAttribute("viewBox", `0 0 ${w} ${Math.max(hgt, cell)}`);
    this.el.setAttribute("width", String(w));
    this.el.setAttribute("height", String(Math.max(hgt, cell)));
    let ones = 0;
    bytes.forEach((b, bi) => {
      const row = Math.floor(bi / per);
      const col = bi % per;
      for (let p = 0; p < 8; p++) {
        const v = (b >> (7 - p)) & 1;
        ones += v;
        const k = bi * 8 + p;
        const r = s("rect", {
          x: col * (byteW + byteGap) + p * (cell + gap),
          y: row * (cell + gap * 2),
          width: cell,
          height: cell,
          class: `${this.o.kind === "xor" ? "xor" : "bit"}-${v}`,
          "data-bit": k,
        });
        r.appendChild(s("title", null, `bit ${k} (byte ${bi}, bit ${7 - p} from LSB): ${v}`));
        this.cells.push(r);
        this.el.appendChild(r);
      }
    });
    const n = bytes.length * 8;
    this.el.setAttribute("aria-label", `${this.o.label}: ${n} bits, ${ones} set`);
    if (this.o.onPick) {
      this.el.onclick = (e) => {
        const t = e.target as Element;
        const k = Number(t.getAttribute?.("data-bit"));
        if (Number.isInteger(k) && t.hasAttribute("data-bit")) this.o.onPick?.(k);
      };
    }
    if (this.selected >= 0) this.select(this.selected);
  }

  select(k: number): void {
    this.cells[this.selected]?.classList.remove("bit-sel");
    this.selected = k;
    this.cells[k]?.classList.add("bit-sel");
  }
}

export function hexBytes(hex: string): number[] {
  const out: number[] = [];
  for (let i = 0; i + 1 < hex.length; i += 2) out.push(parseInt(hex.slice(i, i + 2), 16));
  return out;
}

export function bitAt(hex: string, k: number): number {
  const b = hexBytes(hex)[Math.floor(k / 8)] ?? 0;
  return (b >> (7 - (k % 8))) & 1;
}

// ---------- histogram ----------

export interface Range {
  lo: number;
  hi: number;
}

/** Visible distance range: wherever observed counts exist or the expected
 * count is at least 0.5% of its peak. */
export function histogramRange(observed: number[], expected: number[]): Range {
  const peak = Math.max(0, ...expected);
  let lo = observed.length;
  let hi = -1;
  for (let k = 0; k < observed.length; k++) {
    if ((observed[k] ?? 0) > 0 || (expected[k] ?? 0) >= peak * 0.005) {
      lo = Math.min(lo, k);
      hi = Math.max(hi, k);
    }
  }
  if (hi < lo) return { lo: 0, hi: Math.max(0, observed.length - 1) };
  return { lo, hi };
}

export function histogram(observed: number[], expected: number[], idealMean: number, label: string): SVGSVGElement {
  const { lo, hi } = histogramRange(observed, expected);
  const W = 720;
  const H = 220;
  const pad = { l: 44, r: 12, t: 12, b: 30 };
  const n = hi - lo + 1;
  const bw = (W - pad.l - pad.r) / n;
  const maxY = Math.max(1, ...observed.slice(lo, hi + 1), ...expected.slice(lo, hi + 1));
  const y = (v: number) => pad.t + (H - pad.t - pad.b) * (1 - v / maxY);
  const svg = s("svg", { class: "chart", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": label, preserveAspectRatio: "xMidYMid meet" });
  svg.appendChild(s("line", { x1: pad.l, y1: H - pad.b, x2: W - pad.r, y2: H - pad.b, class: "axis" }));
  for (const f of [0.5, 1]) {
    svg.appendChild(s("line", { x1: pad.l, y1: y(maxY * f), x2: W - pad.r, y2: y(maxY * f), class: "gridline" }));
    svg.appendChild(s("text", { x: pad.l - 6, y: y(maxY * f) + 4, class: "tick", "text-anchor": "end" }, String(Math.round(maxY * f))));
  }
  for (let k = lo; k <= hi; k++) {
    const v = observed[k] ?? 0;
    if (v > 0) {
      const r = s("rect", { x: pad.l + (k - lo) * bw + bw * 0.1, y: y(v), width: Math.max(1, bw * 0.8), height: H - pad.b - y(v), class: "bar" });
      r.appendChild(s("title", null, `distance ${k}: observed ${v}, expected ${(expected[k] ?? 0).toFixed(2)}`));
      svg.appendChild(r);
    }
  }
  const pts: string[] = [];
  for (let k = lo; k <= hi; k++) pts.push(`${(pad.l + (k - lo + 0.5) * bw).toFixed(1)},${y(expected[k] ?? 0).toFixed(1)}`);
  svg.appendChild(s("polyline", { points: pts.join(" "), class: "ref-line" }));
  if (idealMean >= lo && idealMean <= hi) {
    const x = pad.l + (idealMean - lo + 0.5) * bw;
    svg.appendChild(s("line", { x1: x, y1: pad.t, x2: x, y2: H - pad.b, class: "ref-mark" }));
    svg.appendChild(s("text", { x: x + 4, y: pad.t + 10, class: "tick" }, `ideal ${idealMean}`));
  }
  const step = Math.max(1, Math.ceil(n / 12));
  for (let k = lo; k <= hi; k += step) {
    svg.appendChild(s("text", { x: pad.l + (k - lo + 0.5) * bw, y: H - pad.b + 16, class: "tick", "text-anchor": "middle" }, String(k)));
  }
  svg.appendChild(s("text", { x: W - pad.r, y: H - 2, class: "tick", "text-anchor": "end" }, "Hamming distance (bits)"));
  return svg;
}

// ---------- per-bit frequency ----------

export function bitFrequency(flips: number[], trials: number, label: string): SVGSVGElement {
  const W = 720;
  const H = 160;
  const pad = { l: 44, r: 12, t: 12, b: 24 };
  const freqs = flips.map((f) => (trials > 0 ? f / trials : 0));
  const dev = Math.max(0.02, ...freqs.map((f) => Math.abs(f - 0.5))) * 1.15;
  const y = (v: number) => pad.t + ((H - pad.t - pad.b) * (0.5 + dev - v)) / (2 * dev);
  const bw = (W - pad.l - pad.r) / Math.max(1, freqs.length);
  const svg = s("svg", { class: "chart", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": label, preserveAspectRatio: "xMidYMid meet" });
  const mid = y(0.5);
  svg.appendChild(s("line", { x1: pad.l, y1: mid, x2: W - pad.r, y2: mid, class: "ref-mark" }));
  for (const v of [0.5 + dev / 1.15, 0.5, 0.5 - dev / 1.15]) {
    svg.appendChild(s("text", { x: pad.l - 6, y: y(v) + 4, class: "tick", "text-anchor": "end" }, v.toFixed(3)));
  }
  freqs.forEach((f, i) => {
    const top = Math.min(y(f), mid);
    const r = s("rect", { x: pad.l + i * bw, y: top, width: Math.max(0.6, bw * 0.85), height: Math.max(0.5, Math.abs(y(f) - mid)), class: "bar" });
    r.appendChild(s("title", null, `output bit ${i} (MSB-first): flipped ${flips[i]} of ${trials} (${(f * 100).toFixed(2)} %)`));
    svg.appendChild(r);
  });
  svg.appendChild(s("text", { x: pad.l, y: H - 6, class: "tick" }, "bit 0 (MSB)"));
  svg.appendChild(s("text", { x: W - pad.r, y: H - 6, class: "tick", "text-anchor": "end" }, `bit ${freqs.length - 1}`));
  return svg;
}

// ---------- ranked horizontal bars ----------

export interface BarDatum {
  label: string;
  value: number;
  min: number;
  max: number;
  samples: number[];
  text: string;
}

export function rankedBars(data: BarDatum[], higherIsBetter: boolean, axisLabel: string): SVGSVGElement {
  const sorted = [...data].sort((a, b) => (higherIsBetter ? b.value - a.value : a.value - b.value));
  const rowH = 26;
  const W = 720;
  const pad = { l: 130, r: 150, t: 8, b: 24 };
  const H = pad.t + pad.b + rowH * sorted.length;
  const maxV = Math.max(1e-9, ...sorted.map((d) => Math.max(d.max, d.value)));
  const x = (v: number) => pad.l + ((W - pad.l - pad.r) * v) / maxV;
  const svg = s("svg", { class: "chart", viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": `${axisLabel} ranking`, preserveAspectRatio: "xMinYMin meet" });
  sorted.forEach((d, i) => {
    const cy = pad.t + i * rowH + rowH / 2;
    svg.appendChild(s("text", { x: pad.l - 8, y: cy + 4, class: "tick label-strong", "text-anchor": "end" }, d.label));
    const bar = s("rect", { x: pad.l, y: cy - 7, width: Math.max(1, x(d.value) - pad.l), height: 14, class: i === 0 ? "bar bar-top" : "bar" });
    bar.appendChild(s("title", null, `${d.label}: median ${d.text}`));
    svg.appendChild(bar);
    svg.appendChild(s("line", { x1: x(d.min), y1: cy, x2: x(d.max), y2: cy, class: "range" }));
    for (const v of d.samples) svg.appendChild(s("circle", { cx: x(v), cy, r: 2.4, class: "dot" }));
    svg.appendChild(s("text", { x: W - pad.r + 8, y: cy + 4, class: "tick mono-t" }, d.text));
  });
  svg.appendChild(s("line", { x1: pad.l, y1: H - pad.b, x2: W - pad.r, y2: H - pad.b, class: "axis" }));
  svg.appendChild(s("text", { x: pad.l, y: H - 6, class: "tick" }, "0"));
  svg.appendChild(s("text", { x: W - pad.r, y: H - 6, class: "tick", "text-anchor": "end" }, axisLabel));
  return svg;
}
