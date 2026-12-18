/**
 * Link to a shopping search for a recommended brand. It is a plain search page,
 * so no price is claimed and no extra API is needed.
 */
export function shopHref(brand: string, label: string): string {
  const qs = new URLSearchParams({ query: `${brand} ${label}` });
  return `https://search.shopping.naver.com/search/all?${qs.toString()}`;
}
