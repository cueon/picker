import { describe, expect, it, vi } from "vitest";
import { AnswerCache } from "./cache";

const minutes = (n: number) => n * 60_000;

describe("AnswerCache", () => {
  it("같은 질문은 기간 안에서 한 번만 불러온다", async () => {
    const cache = new AnswerCache(() => 0);
    const load = vi.fn(async () => "답");
    expect(await cache.get("k", load, () => minutes(5))).toBe("답");
    expect(await cache.get("k", load, () => minutes(5))).toBe("답");
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("기간이 지나면 다시 불러온다", async () => {
    let t = 0;
    const cache = new AnswerCache(() => t);
    const load = vi.fn(async () => "답");
    await cache.get("k", load, () => minutes(5));
    t = minutes(5) + 1;
    await cache.get("k", load, () => minutes(5));
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("동시에 묻는 두 곳은 요청 하나를 나눠 쓴다", async () => {
    const cache = new AnswerCache(() => 0);
    let resolve!: (v: string) => void;
    const load = vi.fn(() => new Promise<string>((r) => (resolve = r)));
    const a = cache.get("k", load, () => minutes(5));
    const b = cache.get("k", load, () => minutes(5));
    resolve("답");
    expect(await a).toBe("답");
    expect(await b).toBe("답");
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("실패한 답은 기억하지 않아서 다시 시도하면 정말 다시 요청한다", async () => {
    const cache = new AnswerCache(() => 0);
    const load = vi.fn().mockRejectedValueOnce(new Error("실패")).mockResolvedValueOnce("답");
    await expect(cache.get("k", load, () => minutes(5))).rejects.toThrow("실패");
    expect(await cache.get("k", load, () => minutes(5))).toBe("답");
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("답에 따라 기억하는 기간을 줄일 수 있다", async () => {
    let t = 0;
    const cache = new AnswerCache(() => t);
    const load = vi.fn(async () => ({ complete: false }));
    const ttl = (a: { complete: boolean }) => (a.complete ? minutes(5) : 30_000);
    await cache.get("k", load, ttl);
    t = 31_000;
    await cache.get("k", load, ttl);
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("질문(key)마다 따로 기억한다", async () => {
    const cache = new AnswerCache(() => 0);
    const load = vi.fn(async () => "답");
    await cache.get("a", load, () => minutes(5));
    await cache.get("b", load, () => minutes(5));
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("forget으로 지운 답은 다시 불러온다", async () => {
    const cache = new AnswerCache(() => 0);
    const load = vi.fn(async () => "답");
    await cache.get("k", load, () => minutes(5));
    cache.forget("k");
    await cache.get("k", load, () => minutes(5));
    expect(load).toHaveBeenCalledTimes(2);
  });
});
