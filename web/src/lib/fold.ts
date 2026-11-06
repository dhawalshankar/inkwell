// fold is text as searches compare it: case and accents ignored, so "zoe weiss" finds "Zoe Weiß".
export function fold(s: string) {
  return s.toLocaleLowerCase("de-DE").normalize("NFD").replace(/\p{M}/gu, "").replace(/ß/g, "ss");
}
