const euro = new Intl.NumberFormat("de-DE", { style: "currency", currency: "EUR" });

export const formatEuro = (cents: number) => euro.format(cents / 100);

// parseEuro reads "200", "200,50" or "1.200,5" as cents; null if it isn't an amount.
export function parseEuro(text: string) {
  const plain = text.trim().replace(/\s|€/g, "").replace(/\.(?=\d{3}(\D|$))/g, "").replace(",", ".");
  if (!/^\d+(\.\d{1,2})?$/.test(plain)) return null;
  return Math.round(Number(plain) * 100);
}

// euroInput is cents as a text field holds them: "200" or "200,50".
export const euroInput = (cents: number) => String(cents / 100).replace(".", ",");
