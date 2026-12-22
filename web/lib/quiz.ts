// 오늘의 AI 맞히기: 매일 같은 5문제, 두 브랜드 중 AI가 더 많이 추천한 쪽을 고른다.
export type QuizBrand = { id: string; name: string };
export type QuizQuestion = { category: string; categoryName: string; a: QuizBrand; b: QuizBrand };
export type QuizToday = { week: string; date: string; questions: QuizQuestion[] };
export type QuizAnswer = { correct: boolean; winner: string; aRank: number; bRank: number };

export type Mark = "O" | "X";
export type QuizRecord = { date: string; marks: Mark[] };

const RECORD = "picker-quiz-day";
const DAYS = "picker-quiz-days";

export function loadRecord(date: string): QuizRecord | null {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(RECORD) ?? "null");
    const r = v as QuizRecord | null;
    if (r && r.date === date && Array.isArray(r.marks) && r.marks.every((m) => m === "O" || m === "X")) return r;
  } catch {
    // 저장소를 못 읽으면 오늘 처음 푸는 것으로 친다.
  }
  return null;
}

export function saveRecord(rec: QuizRecord): void {
  try {
    localStorage.setItem(RECORD, JSON.stringify(rec));
  } catch {
    // 저장하지 못해도 오늘 푸는 데는 지장이 없다.
  }
}

export function loadDays(): string[] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(DAYS) ?? "[]");
    return Array.isArray(v) ? v.filter((d): d is string => typeof d === "string") : [];
  } catch {
    return [];
  }
}

/** 끝까지 푼 날을 기록한다. 같은 날은 한 번만, 최근 60일까지만 남긴다. */
export function addDay(date: string): string[] {
  const days = loadDays();
  if (!days.includes(date)) days.push(date);
  const kept = days.sort().slice(-60);
  try {
    localStorage.setItem(DAYS, JSON.stringify(kept));
  } catch {
    // 기록하지 못해도 결과는 그대로 보여 준다.
  }
  return kept;
}

const DAY = 86_400_000;
const dayNumber = (d: string) => Math.floor(Date.parse(d + "T00:00:00Z") / DAY);

/** 오늘(아직 안 풀었으면 어제)부터 거꾸로 이어서 푼 날 수. */
export function streak(days: string[], today: string): number {
  const set = new Set(days.map(dayNumber));
  let n = dayNumber(today);
  if (!set.has(n)) n -= 1;
  let count = 0;
  while (set.has(n)) {
    count += 1;
    n -= 1;
  }
  return count;
}

export function score(marks: Mark[]): number {
  return marks.filter((m) => m === "O").length;
}

export function verdict(correct: number, total: number): string {
  if (total > 0 && correct === total) return "AI 마음을 다 읽었어요";
  if (correct * 2 >= total) return "AI 취향을 꽤 알아요";
  return "AI는 생각보다 의외예요";
}

/** 공유 글. 문제와 정답은 담지 않고 점수만 알린다. */
export function shareText(date: string, marks: Mark[], url: string): string {
  return [`Picker 오늘의 AI 맞히기 ${date}`, `${score(marks)}/${marks.length}  ${marks.join(" ")}`, "AI가 더 많이 추천한 브랜드를 맞혀 보세요", url].join("\n");
}
