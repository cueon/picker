export type Brand = { id: string; name: string };
export type Appearance = { category: string; categoryName: string; rank: number };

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
export type Pick = { rank: number; brandId: string; name: string };
export type SituationItem = {
  label: string;
  categoryName?: string;
  service: boolean;
  found: boolean;
  picks: Pick[];
};
export type SituationResult = {
  week: string;
  id: string;
  name: string;
  desc: string;
  items: SituationItem[];
  found: number;
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, init);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error ?? "요청에 실패했어요. 잠시 후 다시 시도해 주세요.");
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
  request<{ week: string; card: Card }>(`/api/brands/${encodeURIComponent(id)}`);

export type Status = { ready: boolean; week?: string; brands?: number; categories?: number };

export const getStatus = () => request<Status>("/api/status");
