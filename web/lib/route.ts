// A situation or a category has its own address ("/situation/living-alone/"), and the
// older "?id=" form still opens. This reads the part of the address after the prefix.
export function pathSegment(prefix: string): string {
  if (typeof window === "undefined") return "";
  const m = window.location.pathname.match(new RegExp(`^/${prefix}/([^/]+)/?$`));
  return m ? decodeURIComponent(m[1]) : "";
}

// Where GenRank.com shows a category, the source of the ranking.
export function genRankHref(category: string): string {
  return `https://www.genrank.com/en-us/c/${encodeURIComponent(category)}`;
}
