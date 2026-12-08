import { describe, expect, it, vi } from "vitest";
import type { Algorithm } from "./api";
import { AlgorithmPicker, DigestCard, notice, Progress, statusTag, textField } from "./components";

const ALGS: Algorithm[] = [
  { id: "sha256", name: "SHA-256", family: "SHA-2", digestBits: 256, digestBytes: 32, legacy: false, library: "crypto/sha256", note: "" },
  { id: "md5", name: "MD5", family: "Legacy", digestBits: 128, digestBytes: 16, legacy: true, library: "crypto/md5", note: "Weak" },
];

describe("UI components", () => {
  it("updates Progress bar width and indeterminate state", () => {
    const p = new Progress("Hashing");
    p.set(0.5);
    expect(p.el.getAttribute("aria-valuenow")).toBe("50");
    expect(p.el.classList.contains("indeterminate")).toBe(false);

    p.set(null);
    expect(p.el.classList.contains("indeterminate")).toBe(true);
    expect(p.el.hasAttribute("aria-valuenow")).toBe(false);
  });

  it("renders DigestCard formats, stale state, and copies full value", async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });

    const card = new DigestCard(
      { algorithmId: "sha256", name: "SHA-256", bits: 256, hex: "ab12", base64: "qxI=" },
      "lower",
      false,
    );
    expect(card.el.textContent).toContain("ab12");

    card.setView("upper");
    expect(card.el.textContent).toContain("AB12");

    card.setView("base64");
    expect(card.el.textContent).toContain("qxI=");

    card.el.querySelector("button")?.click();
    await Promise.resolve();
    expect(writeText).toHaveBeenCalledWith("qxI=");

    card.setStale(true);
    expect(card.el.classList.contains("stale")).toBe(true);
  });

  it("escapes untrusted text in notice and statusTag", () => {
    const payload = '<img src=x onerror="alert(1)">';
    const n = notice("error", payload);
    const t = statusTag("MISMATCH", payload);
    expect(n.querySelector("img")).toBeNull();
    expect(t.querySelector("img")).toBeNull();
    expect(n.textContent).toContain(payload);
    expect(t.textContent).toContain(payload);
  });

  it("toggles textField errors and AlgorithmPicker selection", () => {
    const tf = textField("Debounce", "180", () => {});
    tf.setError("Out of range");
    expect(tf.input.getAttribute("aria-invalid")).toBe("true");
    tf.setError("");
    expect(tf.input.getAttribute("aria-invalid")).toBe("false");

    const onChange = vi.fn();
    const picker = new AlgorithmPicker(ALGS, ["sha256"], onChange);
    expect(picker.selected).toEqual(["sha256"]);
    const boxes = picker.el.querySelectorAll<HTMLInputElement>("input[type=checkbox]");
    boxes[1]!.checked = true;
    boxes[1]!.dispatchEvent(new Event("change"));
    expect(picker.selected).toEqual(["sha256", "md5"]);
    expect(onChange).toHaveBeenCalledWith(["sha256", "md5"]);
  });
});
