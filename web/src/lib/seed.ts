export const inks = ["amber", "amethyst", "emerald", "ruby", "sapphire", "steel"] as const;

export type SeedInk = (typeof inks)[number];

// FNV-1a, so a slug always maps to the same shape and colour.
export function hash(s: string) {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return h >>> 0;
}

export function seededInk(seed: number): SeedInk {
  return inks[seed % inks.length];
}

// Two letters for a name: the initials of the first two words, or the first two
// letters of a single word. Leading articles and "Team" are skipped.
export function monogram(name: string) {
  const words = name.replace(/^(die|der|das|team)\s+/i, "").split(/[\s&_.-]+/).filter(Boolean);
  const letters = words.length > 1 ? words[0][0] + words[1][0] : (words[0] ?? "?").slice(0, 2);
  return letters.toUpperCase();
}
