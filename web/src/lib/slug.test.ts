import { describe, expect, it } from "vitest";
import { slugify } from "./slug";

describe("slugify", () => {
  it("spells out umlauts and joins words with single hyphens", () => {
    expect(slugify("Tintenfische Köln")).toBe("tintenfische-koeln");
    expect(slugify("  Die Wandelnden -- Laternen! ")).toBe("die-wandelnden-laternen");
    expect(slugify("Straße der Élite")).toBe("strasse-der-elite");
    expect(slugify("¡¿")).toBe("");
  });
  it("stays within 60 characters without a trailing hyphen", () => {
    const s = slugify("a".repeat(59) + " b");
    expect(s).toBe("a".repeat(59));
  });
});
