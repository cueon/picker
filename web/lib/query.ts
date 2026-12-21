/** Shortest search the server answers; a single character would match half of everything. */
export const MIN_QUERY = 2;

/** The query as it is sent: trimmed, or empty when it is too short to search. */
export function searchable(raw: string): string {
  const q = raw.trim();
  return [...q].length >= MIN_QUERY ? q : "";
}

/** Products have a shop to go to; people, places and apps do not. */
export function isShoppable(categoryKey: string): boolean {
  return categoryKey.startsWith("products-");
}
