export type Trend = "up" | "down" | "same" | "new";

export type Brand = { id: string; name: string };
export type Appearance = {
  category: string;
  categoryName: string;
  rank: number;
  trend?: Trend;
  prevRank?: number;
};

export type ReceiptLine = {
  input: string;
  status: "matched" | "suggest" | "none";
  brand?: Brand;
  best?: Appearance;
  categories?: number;
  candidates?: Brand[];
};

export type Receipt = {
  week: string;
  prevWeek?: string;
  lines: ReceiptLine[];
  summary: { matched: number; total: number };
};

export type Card = {
  id: string;
  name: string;
  appearances: Appearance[];
  summary: { categories: number; firstPlace: number; avgRank: number };
  coBrands: { id: string; name: string; shared: number }[];
};

export type SituationSummary = { id: string; name: string; desc: string; count: number };
export type Pick = {
  rank: number;
  brandId: string;
  name: string;
  trend?: Trend;
  prevRank?: number;
};
export type Favorite = { brandId: string; name: string; count: number };
export type SituationItem = {
  label: string;
  categoryName?: string;
  service: boolean;
  found: boolean;
  picks: Pick[];
};
export type SituationResult = {
  week: string;
  prevWeek?: string;
  id: string;
  name: string;
  desc: string;
  items: SituationItem[];
  found: number;
  favorites: Favorite[];
};

/** An answer the server gave on purpose; retrying a 4xx would only get the same answer. */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

/** Worth trying again: the network failed or the server had a problem, not the request. */
export function isRetryable(e: Error): boolean {
  return !(e instanceof ApiError) || e.status >= 500;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, init);
  } catch {
    throw new Error("서버에 연결하지 못했어요. 잠시 후 다시 시도해 주세요.");
  }
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(body.error ?? "요청에 실패했어요. 잠시 후 다시 시도해 주세요.", res.status);
  return body as T;
}

export const getSituations = () => request<{ situations: SituationSummary[] }>("/api/situations");

export const getSituation = (id: string) => request<SituationResult>(`/api/situations/${encodeURIComponent(id)}`);

export const makeReceipt = (items: string[]) =>
  request<Receipt>("/api/receipt", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ items }),
  });

export const getBrand = (id: string) =>
  request<{ week: string; prevWeek?: string; card: Card }>(`/api/brands/${encodeURIComponent(id)}`);

export type Status = { ready: boolean; week?: string; prevWeek?: string; brands?: number; categories?: number };

export const getStatus = () => request<Status>("/api/status");

export type Leader = { rank: number; name: string };
export type CategoryHit = {
  key: string;
  name: string;
  brands: number;
  via: "name" | "term" | "question";
  leaders: Leader[];
};
export type SearchResult = {
  week: string;
  query: string;
  categories: CategoryHit[];
  brands: Brand[];
  limited?: boolean;
};
export type CategoryPage = {
  week: string;
  prevWeek?: string;
  key: string;
  name: string;
  brands: number;
  picks: Pick[];
  complete: boolean;
  leaders: Leader[];
};

export const search = (q: string) => request<SearchResult>(`/api/search?q=${encodeURIComponent(q)}`);

export const getCategory = (key: string) => request<CategoryPage>(`/api/categories/${encodeURIComponent(key)}`);
