import { AnswerCache } from "./cache";
import type { QuizAnswer, QuizQuestion, QuizToday } from "./quiz";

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

export type SituationSummary = { id: string; name: string; desc: string; count: number; anchor?: string };
export type Pick = {
  rank: number;
  brandId: string;
  name: string;
  trend?: Trend;
  prevRank?: number;
};
export type Favorite = { brandId: string; name: string; count: number };
export type Highlight = {
  item: string;
  brandId: string;
  name: string;
  rank: number;
  count: number;
  total: number;
  cells: { model_id: string; trials: number; mentions: number }[];
};

export type SituationItem = {
  label: string;
  category?: string;
  asked?: string[];
  categoryName?: string;
  service: boolean;
  /** Days before the anchor day to get it: our own suggestion, not GenRank.com's. */
  lead?: number;
  found: boolean;
  picks: Pick[];
  agreement?: Record<string, Agreement>;
  /** For a situation with market "ja": the first places when the AI services are asked in Japanese. */
  japanese?: AbroadPick[];
  japaneseWeek?: string;
};
export type SituationResult = {
  week: string;
  prevWeek?: string;
  id: string;
  name: string;
  desc: string;
  /** The day the situation is about ("입주일"), when it can be laid out on a calendar. */
  anchor?: string;
  /** "ja" when each item also shows the answer to the same question in Japanese. */
  market?: "ja";
  items: SituationItem[];
  found: number;
  /** Made on the spot from a searched word. */
  topic?: boolean;
  /** For a topic: "questions" when the questions GenRank asked the AI services about each category pointed at it. */
  basis?: "questions" | "nearest";
  favorites: Favorite[];
  changes?: Change[];
  ais?: AI[];
  unanimous: Highlight[];
  split: Highlight[];
  agreementReady: boolean;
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

const answers = new AnswerCache();
const FIVE_MINUTES = 5 * 60_000;
const HALF_MINUTE = 30_000;

/** A GET whose answer may be remembered; the server keeps incomplete answers for less, and so do we. */
const remembered = <T>(path: string, ttl: (answer: T) => number = () => FIVE_MINUTES) =>
  answers.get(path, () => request<T>(path), ttl);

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

export const getSituations = () => remembered<{ situations: SituationSummary[] }>("/api/situations");

export const getSituation = (id: string) => remembered<SituationResult>(`/api/situations/${encodeURIComponent(id)}`);

export const getTopic = (word: string) => remembered<SituationResult>(`/api/topics?q=${encodeURIComponent(word)}`);

export const makeReceipt = (items: string[]) =>
  request<Receipt>("/api/receipt", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ items }),
  });

export const getBrand = (id: string) =>
  remembered<{ week: string; prevWeek?: string; card: Card }>(`/api/brands/${encodeURIComponent(id)}`);

export type Status = { ready: boolean; week?: string; prevWeek?: string; brands?: number; categories?: number };

export const getStatus = () => remembered<Status>("/api/status", () => HALF_MINUTE);

export type Leader = { rank: number; name: string };
export type CategoryHit = {
  key: string;
  name: string;
  brands: number;
  via: "name" | "term" | "question";
  leaders: Leader[];
};
export type SituationHit = { id: string; name: string; desc: string; items: number };
/** A checklist the words can make on the spot, from the shoppable categories they lead to. */
export type TopicHit = { word: string; items: number; names: string[]; basis?: "questions" | "nearest" };
export type SearchResult = {
  week: string;
  query: string;
  /** Checklists the words mean ("자취 시작"). Missing in an answer from before this field existed. */
  situations?: SituationHit[];
  topic?: TopicHit;
  categories: CategoryHit[];
  brands: Brand[];
  limited?: boolean;
};
export type AI = { modelId: string; label: string };
export type Agreement = {
  count: number;
  total: number;
  cells: { model_id: string; trials: number; mentions: number }[];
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
  ais?: AI[];
  agreement?: Record<string, Agreement>;
};

export const search = (q: string) =>
  remembered<SearchResult>(`/api/search?q=${encodeURIComponent(q)}`, (a) => (a.limited ? HALF_MINUTE : FIVE_MINUTES));

const categoryPath = (key: string) => `/api/categories/${encodeURIComponent(key)}`;

/** For "try again" on a page that only had the top three: ask the server again, not the memory. */
export const forgetCategory = (key: string) => answers.forget(categoryPath(key));

export const getCategory = (key: string) =>
  remembered<CategoryPage>(categoryPath(key), (a) => (a.complete ? FIVE_MINUTES : HALF_MINUTE));

// 지난주보다 순위가 움직인 브랜드.
export type Change = { item: string; name: string; rank: number; prevRank?: number; trend: "up" | "down" | "new" };

export function changeText(c: Change): string {
  if (c.trend === "new") return "이번 주 새로 순위에 올랐어요";
  if (c.trend === "up" && c.rank === 1) return `지난주 ${c.prevRank}위에서 1위로 올라 1위가 바뀌었어요`;
  if (c.trend === "up") return `지난주 ${c.prevRank}위에서 ${c.rank}위로 올랐어요`;
  return `지난주 ${c.prevRank}위에서 ${c.rank}위로 내려갔어요`;
}

export const getQuiz = () => request<QuizToday>("/api/quiz");

export const getQuizAnswer = (q: QuizQuestion, pick: string) => {
  const qs = new URLSearchParams({ category: q.category, a: q.a.id, b: q.b.id, pick });
  return request<QuizAnswer>(`/api/quiz/answer?${qs.toString()}`);
};

export type Origin = "KR" | "JP" | "ETC" | "";
export type AbroadPick = { rank: number; name: string; origin: Origin };
export type AbroadRow = { key: string; label: string; kr: AbroadPick[]; jp: AbroadPick[]; krWeek?: string; jpWeek?: string };
export type AbroadCount = { home: number; classified: number; categories: number };
export type Abroad = {
  ready: boolean;
  krWeek: string;
  jpWeeks: string[];
  rows: AbroadRow[];
  summary: { kr: AbroadCount; jp: AbroadCount };
};

export const getAbroad = () => request<Abroad>("/api/abroad");

export type PlaceKind = { key: string; label: string; indoor: boolean };
export type PlaceRegion = { slug: string; name: string; lat: number; lon: number; kinds: string[] };
export type Venue = { name: string; now: number; mentions: number; trials: number; meanRank?: number };
export type PlaceBoard = { slug: string; question: string; week: string; from: string; to: string; asked: number; venues: Venue[] };
export type PlaceBoards = { region: { slug: string; name: string; lat: number; lon: number }; boards: { kind: PlaceKind; board: PlaceBoard }[] };

export const getPlaces = () => remembered<{ ready: boolean; kinds: PlaceKind[]; regions: PlaceRegion[] }>("/api/places");

export const getPlacesOf = (region: string) => remembered<PlaceBoards>(`/api/places/${encodeURIComponent(region)}`);
