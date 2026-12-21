import { describe, expect, it } from "vitest";
import { THEME_KEY, nextTheme, parseTheme, themeInitScript } from "./theme";

describe("parseTheme", () => {
  it("저장된 light, dark만 선택으로 본다", () => {
    expect(parseTheme("light")).toBe("light");
    expect(parseTheme("dark")).toBe("dark");
  });
  it("그 밖의 값이나 없음은 기기 설정을 따른다", () => {
    expect(parseTheme(null)).toBe("system");
    expect(parseTheme("system")).toBe("system");
    expect(parseTheme("purple")).toBe("system");
  });
});

describe("nextTheme", () => {
  it("자동, 다크, 라이트 순서로 돌아온다", () => {
    expect(nextTheme("system")).toBe("dark");
    expect(nextTheme("dark")).toBe("light");
    expect(nextTheme("light")).toBe("system");
  });
});

describe("themeInitScript", () => {
  const run = (stored: string | null) => {
    const html: { dataset: Record<string, string> } = { dataset: {} };
    const fakeWindow = { localStorage: { getItem: (k: string) => (k === THEME_KEY ? stored : null) }, document: { documentElement: html } };
    new Function("localStorage", "document", themeInitScript)(fakeWindow.localStorage, fakeWindow.document);
    return html.dataset.theme;
  };
  it("저장된 선택을 그림이 그려지기 전에 적용한다", () => {
    expect(run("dark")).toBe("dark");
    expect(run("light")).toBe("light");
  });
  it("저장된 값이 없거나 이상하면 아무것도 하지 않는다", () => {
    expect(run(null)).toBeUndefined();
    expect(run("purple")).toBeUndefined();
  });
  it("저장소를 못 읽어도 화면이 깨지지 않는다", () => {
    const boom = () => {
      throw new Error("blocked");
    };
    expect(() => new Function("localStorage", "document", themeInitScript)({ getItem: boom }, { documentElement: { dataset: {} } })).not.toThrow();
  });
});
