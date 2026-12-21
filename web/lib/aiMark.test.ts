import { describe, expect, it } from "vitest";
import { markOf } from "./aiMark";
import { verdictsOf } from "./agreement";

describe("markOf", () => {
  it("여섯 서비스를 모델 아이디로 알아본다", () => {
    expect(markOf("openai/gpt-5", "ChatGPT").id).toBe("chatgpt");
    expect(markOf("anthropic/claude-x", "Claude").id).toBe("claude");
    expect(markOf("google/gemini-3", "Gemini").id).toBe("gemini");
    expect(markOf("serpapi/google-ai-overview", "구글 AI 개요").id).toBe("google");
    expect(markOf("serpapi/naver-ai-overview", "네이버 AI 브리핑").id).toBe("naver-briefing");
    expect(markOf("serpapi/naver-ai-mode", "네이버 AI탭").id).toBe("naver-tab");
  });
  it("같은 로고를 쓰는 서비스는 설명 글자로 구분된다", () => {
    const a = markOf("serpapi/naver-ai-overview", "");
    const b = markOf("serpapi/naver-ai-mode", "");
    expect(a.path).toBe(b.path);
    expect(a.caption).not.toBe(b.caption);
  });
  it("ChatGPT는 공식 로고 파일을 쓰고 경로로 다시 그리지 않는다", () => {
    const m = markOf("openai/gpt-5", "ChatGPT");
    expect(m.official).toBe("chatgpt");
    expect(m.path).toBeNull();
  });
  it("모르는 서비스는 이름만 보여 준다", () => {
    const m = markOf("x/y", "새 AI");
    expect(m.caption).toBe("새 AI");
    expect(m.path).toBeNull();
  });
});

describe("verdictsOf", () => {
  const ais = [
    { modelId: "openai/a", label: "ChatGPT" },
    { modelId: "anthropic/b", label: "Claude" },
  ];
  it("언급이 있으면 추천, 없으면 추천하지 않음", () => {
    const v = verdictsOf(ais, [
      { trials: 5, mentions: 2 },
      { trials: 5, mentions: 0 },
    ]);
    expect(v.map((x) => x.on)).toEqual([true, false]);
    expect(v[1].detail).toBe("Claude: 추천하지 않았어요");
  });
  it("값이 모자라면 추천하지 않은 것으로 본다", () => {
    expect(verdictsOf(ais, []).every((x) => !x.on)).toBe(true);
  });
});
