// Original line icons and the HashLab bit-grid logomark (local SVG).

import { s } from "./dom";

type Shape = [tag: "path" | "rect" | "circle" | "line" | "polyline", attrs: Record<string, string | number>];

const ICONS: Record<string, Shape[]> = {
  text: [
    ["path", { d: "M4 5h12M10 5v11M7 16h6" }],
  ],
  files: [
    ["path", { d: "M5 3h7l4 4v10H5z" }],
    ["path", { d: "M12 3v4h4" }],
  ],
  folder: [
    ["path", { d: "M3 5h5l2 2h7v9H3z" }],
    ["path", { d: "M6 11h8" }],
  ],
  verify: [
    ["rect", { x: 3.5, y: 3.5, width: 13, height: 13 }],
    ["path", { d: "M6.5 10.5l2.5 2.5 4.5-6" }],
  ],
  avalanche: [
    ["rect", { x: 3.5, y: 3.5, width: 4, height: 4 }],
    ["rect", { x: 12.5, y: 3.5, width: 4, height: 4 }],
    ["rect", { x: 8, y: 12.5, width: 4, height: 4 }],
    ["path", { d: "M5.5 7.5L10 12.5M14.5 7.5L10 12.5" }],
  ],
  benchmark: [
    ["path", { d: "M3 16h14" }],
    ["path", { d: "M5 13h3M5 9.5h7M5 6h10" }],
  ],
  history: [
    ["circle", { cx: 10, cy: 10, r: 6.5 }],
    ["path", { d: "M10 6.5V10l2.5 2" }],
  ],
  settings: [
    ["path", { d: "M3 6h8M14 6h3M3 14h3M9 14h8" }],
    ["rect", { x: 11, y: 4, width: 3, height: 4 }],
    ["rect", { x: 6, y: 12, width: 3, height: 4 }],
  ],
};

export function icon(name: string): SVGSVGElement {
  const el = s("svg", { viewBox: "0 0 20 20", width: 18, height: 18, class: "icon", "aria-hidden": "true", focusable: "false" });
  for (const [tag, attrs] of ICONS[name] ?? []) el.appendChild(s(tag, attrs));
  return el;
}

// 4x4 bit grid read as the nibbles 0xA, 0x5, 0xD, 0x3: a fingerprint-like
// pattern of set (filled) and clear (outlined) bits.
const LOGO_BITS = [
  [1, 0, 1, 0],
  [0, 1, 0, 1],
  [1, 1, 0, 1],
  [0, 0, 1, 1],
];

export function logomark(size = 22): SVGSVGElement {
  const el = s("svg", { viewBox: "0 0 24 24", width: size, height: size, class: "logomark", "aria-hidden": "true", focusable: "false" });
  LOGO_BITS.forEach((row, y) =>
    row.forEach((bit, x) => {
      el.appendChild(
        s("rect", {
          x: 1 + x * 6,
          y: 1 + y * 6,
          width: 4,
          height: 4,
          class: bit ? "logo-on" : "logo-off",
        }),
      );
    }),
  );
  return el;
}
