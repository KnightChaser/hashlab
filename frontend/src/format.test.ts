import { describe, expect, it } from "vitest";
import {
  bytesFull,
  bytesShort,
  digestText,
  duration,
  eta,
  firstLoneSurrogate,
  gbits,
  groupInt,
  isWellFormed,
  nsPerOp,
  num,
  parseFloatIn,
  parseIntIn,
  percent,
  perSecond,
  plural,
  rate,
  splitList,
  toBig,
} from "./format";

describe("format helpers", () => {
  it("parses and groups BigInt decimal strings beyond MAX_SAFE_INTEGER", () => {
    expect(toBig("9007199254740993123")).toBe(9007199254740993123n);
    expect(toBig("not-a-number")).toBe(0n);
    expect(groupInt("9007199254740993123")).toBe("9,007,199,254,740,993,123");
    expect(groupInt(-1234567)).toBe("-1,234,567");
  });

  it("formats byte sizes", () => {
    expect(bytesShort(0)).toBe("0 B");
    expect(bytesShort(1023)).toBe("1023 B");
    expect(bytesShort(1536)).toBe("1.50 KiB");
    expect(bytesShort(-1)).toBe("unknown");
    expect(bytesFull(512)).toBe("512 B");
    expect(bytesFull(1572864)).toBe("1.50 MiB (1,572,864 B)");
  });

  it("formats throughput, latency, duration, and numbers", () => {
    expect(rate(1048576, "MiB/s")).toBe("1.00 MiB/s");
    expect(rate(1_000_000, "MB/s")).toBe("1.00 MB/s");
    expect(rate(0)).toBe("—");
    expect(rate(Number.NaN)).toBe("—");
    expect(gbits(125_000_000)).toBe("1.00 Gbit/s");
    expect(duration(450)).toBe("450 ms");
    expect(duration(2500)).toBe("2.50 s");
    expect(duration(125_000)).toBe("2 min 05 s");
    expect(duration(3660_000)).toBe("1 h 01 min");
    expect(eta(-1)).toBe("estimating");
    expect(nsPerOp(500)).toBe("500.0 ns/op");
    expect(nsPerOp(2500)).toBe("2.50 µs/op");
    expect(perSecond(1_500_000)).toBe("1.50 M/s");
    expect(percent(49.875, 2)).toBe("49.88 %");
    expect(num(undefined)).toBe("undefined");
    expect(num(1234)).toBe("1,234");
  });

  it("detects lone UTF-16 surrogates", () => {
    expect(firstLoneSurrogate("hello 😀")).toBe(-1);
    expect(isWellFormed("hello 😀")).toBe(true);
    expect(firstLoneSurrogate("a\uD800b")).toBe(1);
    expect(isWellFormed("a\uD800b")).toBe(false);
    expect(firstLoneSurrogate("\uDC00")).toBe(0);
    expect(isWellFormed("\uDC00")).toBe(false);
  });

  it("formats digests and validates numeric inputs", () => {
    const d = { hex: "abCD", base64: "q80=" };
    expect(digestText(d, "lower")).toBe("abcd");
    expect(digestText(d, "upper")).toBe("ABCD");
    expect(digestText(d, "base64")).toBe("q80=");

    expect(parseIntIn(" 180 ", 150, 250)).toBe(180);
    expect(parseIntIn("149", 150, 250)).toBeNull();
    expect(parseIntIn("180.5", 150, 250)).toBeNull();
    expect(parseFloatIn("0.25", 0.25, 10)).toBe(0.25);
    expect(parseFloatIn("10.1", 0.25, 10)).toBeNull();
    expect(plural(1, "file")).toBe("1 file");
    expect(plural(2, "file")).toBe("2 files");
    expect(splitList("a, b; c\n\nd")).toEqual(["a", "b", "c", "d"]);
  });
});
