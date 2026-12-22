"use client";

import { useEffect, useState } from "react";
import { Footer } from "@/components/Footer";
import { ErrorBox, Loading } from "@/components/StateViews";
import { getQuiz, getQuizAnswer } from "@/lib/api";
import {
  type Mark,
  type QuizAnswer,
  type QuizToday,
  addDay,
  loadDays,
  loadRecord,
  saveRecord,
  score,
  shareText,
  streak,
  verdict,
} from "@/lib/quiz";
import { useLoad } from "@/lib/useLoad";

function QuizView({ quiz }: { quiz: QuizToday }) {
  const total = quiz.questions.length;
  const [marks, setMarks] = useState<Mark[]>([]);
  const [picked, setPicked] = useState("");
  const [answer, setAnswer] = useState<QuizAnswer | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const [days, setDays] = useState<string[]>([]);

  // 오늘 푼 데까지는 이 브라우저에 남아 있어서, 새로고침해도 이어서 푼다.
  useEffect(() => {
    setMarks(loadRecord(quiz.date)?.marks ?? []);
    setDays(loadDays());
  }, [quiz.date]);

  const index = marks.length;
  const done = total > 0 && index >= total;
  const q = quiz.questions[index];

  async function choose(id: string) {
    if (!q || busy || answer) return;
    setBusy(true);
    setError("");
    try {
      const a = await getQuizAnswer(q, id);
      setPicked(id);
      setAnswer(a);
    } catch (e) {
      setError(e instanceof Error ? e.message : "확인하지 못했어요. 다시 눌러 주세요.");
    } finally {
      setBusy(false);
    }
  }

  function next() {
    if (!answer) return;
    const nextMarks: Mark[] = [...marks, answer.correct ? "O" : "X"];
    saveRecord({ date: quiz.date, marks: nextMarks });
    if (nextMarks.length >= total) setDays(addDay(quiz.date));
    setMarks(nextMarks);
    setPicked("");
    setAnswer(null);
  }

  async function share() {
    const text = shareText(quiz.date, marks, `${window.location.origin}/quiz/`);
    try {
      if (typeof navigator.share === "function") {
        await navigator.share({ title: "Picker 오늘의 AI 맞히기", text });
      } else {
        await navigator.clipboard.writeText(text);
        setNote("결과를 복사했어요. 붙여 넣어 공유해 보세요.");
      }
    } catch (e) {
      if (!(e instanceof DOMException && e.name === "AbortError")) setNote("공유하지 못했어요. 다시 시도해 주세요.");
    }
  }

  if (total === 0) return <ErrorBox message="오늘 문제를 아직 만들지 못했어요. 잠시 후 다시 와 주세요." />;

  if (done) {
    const correct = score(marks);
    return (
      <div className="paper quiz-result">
        <h2>오늘의 AI 맞히기</h2>
        <div className="sub">{quiz.date}</div>
        <div className="quiz-score" aria-label={`${total}문제 중 ${correct}문제를 맞혔어요`}>
          {correct}/{total}
        </div>
        <div className="quiz-marks">{marks.join(" ")}</div>
        <p className="quiz-verdict">{verdict(correct, total)}</p>
        {streak(days, quiz.date) > 1 && <p className="hint">{streak(days, quiz.date)}일 연속으로 풀었어요.</p>}
        <div className="actions">
          <button className="btn" type="button" onClick={share}>
            결과 공유
          </button>
        </div>
        {note && (
          <p className="hint" role="status">
            {note}
          </p>
        )}
        <hr className="rule" />
        <div className="quiz-review">
          {quiz.questions.map((x) => (
            <a key={x.category} className="srclink-row" href={`/category/${encodeURIComponent(x.category)}/`}>
              {x.categoryName}: 순위 전체 보기
            </a>
          ))}
        </div>
        <p className="hint">새 문제는 한국 시간 자정에 바뀌어요.</p>
      </div>
    );
  }

  const choices = [q.a, q.b];
  return (
    <div className="paper">
      <h2>오늘의 AI 맞히기</h2>
      <div className="sub">
        {quiz.date}, {index + 1}/{total}번째
      </div>
      <p className="quiz-q">
        <strong>{q.categoryName}</strong>에서 AI가 더 많이 추천한 브랜드는?
      </p>
      <div className="quiz-choices">
        {choices.map((c, i) => {
          const rank = answer ? (i === 0 ? answer.aRank : answer.bRank) : 0;
          const state = !answer ? "" : c.id === answer.winner ? " right" : c.id === picked ? " wrong" : "";
          return (
            <button key={c.id} type="button" className={`quiz-choice${state}`} disabled={busy || !!answer} onClick={() => choose(c.id)}>
              <span>{c.name}</span>
              {answer && <span className="quiz-rank">AI 추천 {rank}위</span>}
            </button>
          );
        })}
      </div>
      {error && (
        <p className="hint" role="alert">
          {error}
        </p>
      )}
      {answer && (
        <>
          <p className="quiz-result-line" role="status">
            {answer.correct ? "맞았어요." : "아쉬워요."} AI는 {answer.winner === q.a.id ? q.a.name : q.b.name}를 더 앞에 뒀어요.
          </p>
          <div className="actions">
            <button className="btn" type="button" onClick={next}>
              {index + 1 >= total ? "결과 보기" : "다음 문제"}
            </button>
          </div>
        </>
      )}
    </div>
  );
}

export default function QuizPage() {
  const { data, error, retryable, retry } = useLoad(getQuiz, "quiz");
  return (
    <>
      <h1>
        오늘의 <span className="accent">AI 맞히기</span>
      </h1>
      <p className="lead">두 브랜드 중 AI가 더 많이 추천한 쪽을 골라 보세요. 매일 같은 5문제이고, 정답은 GenRank.com의 이번 주 순위예요.</p>
      {error ? <ErrorBox message={error} onRetry={retryable ? retry : undefined} /> : !data ? <Loading label="오늘 문제를 불러오는 중" /> : <QuizView quiz={data} />}
      <Footer week={data?.week} />
    </>
  );
}
