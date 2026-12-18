import { describe, expect, it } from "vitest";
import { ApiError, isRetryable } from "./api";

describe("isRetryable", () => {
  it("서버 문제나 연결 실패는 다시 시도할 가치가 있다", () => {
    expect(isRetryable(new ApiError("준비 중", 503))).toBe(true);
    expect(isRetryable(new Error("서버에 연결하지 못했어요."))).toBe(true);
  });
  it("요청 자체가 틀린 경우(4xx)는 다시 해도 같은 답이다", () => {
    expect(isRetryable(new ApiError("찾을 수 없는 상황이에요.", 404))).toBe(false);
    expect(isRetryable(new ApiError("형식이 올바르지 않아요.", 400))).toBe(false);
  });
});
