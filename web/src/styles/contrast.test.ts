import { expect, test } from "vitest";
import tokensCSS from "./tokens.css?raw";

const tokens = new Map<string, [string, string]>();
for (const m of tokensCSS.matchAll(/--([\w-]+):\s*light-dark\((#[0-9a-f]{6}),\s*(#[0-9a-f]{6})\)/g)) {
  tokens.set(m[1], [m[2], m[3]]);
}

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const backgrounds = ["bg", "surface", "surface-2"];
const inks = ["amber", "amethyst", "emerald", "ruby", "sapphire", "steel"];
const pairs: [string, string][] = [
  ...["text", "muted", "link", "success", "warning", "danger"].flatMap((fg) =>
    backgrounds.map((bg): [string, string] => [fg, bg]),
  ),
  ["accent-fg", "accent"],
  ["live-text", "live-soft"],
  ["win", "win-soft"],
  ["draw", "draw-soft"],
  ["loss", "loss-soft"],
  ["overtime", "overtime-soft"],
  ["danger-fg", "danger"],
  ...inks.flatMap((ink): [string, string][] => [
    [`ink-${ink}`, `ink-${ink}-soft`],
    [`ink-${ink}`, "surface"],
  ]),
];

test.each(pairs)("%s on %s meets WCAG AA in both themes", (fg, bg) => {
  const f = tokens.get(fg);
  const b = tokens.get(bg);
  expect(f && b, `tokens ${fg}/${bg} missing`).toBeTruthy();
  for (const theme of [0, 1]) {
    expect(contrast(f![theme], b![theme]), theme ? "dark" : "light").toBeGreaterThanOrEqual(4.5);
  }
});
