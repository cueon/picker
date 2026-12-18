/** Splits free text on commas and line breaks. */
export function parseItems(text: string): string[] {
  return text
    .split(/[,\n，、]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/** Receipt state lives in the URL so a receipt can be shared as a link. */
export function receiptHref(items: string[]): string {
  const qs = new URLSearchParams();
  items.forEach((item) => qs.append("i", item));
  return `/receipt/?${qs.toString()}`;
}
