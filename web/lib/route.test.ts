import { afterEach, describe, expect, it, vi } from "vitest";
import { genRankHref, pathSegment } from "./route";

afterEach(() => vi.unstubAllGlobals());

function at(pathname: string) {
  vi.stubGlobal("window", { location: { pathname } });
}

describe("pathSegment", () => {
  it("reads the id after the prefix, with or without the closing slash", () => {
    at("/situation/living-alone/");
    expect(pathSegment("situation")).toBe("living-alone");
    at("/category/products-pets-food");
    expect(pathSegment("category")).toBe("products-pets-food");
  });
  it("is empty for the shell address and for other prefixes", () => {
    at("/situation/");
    expect(pathSegment("situation")).toBe("");
    at("/category/x/");
    expect(pathSegment("situation")).toBe("");
  });
});

describe("genRankHref", () => {
  it("points at the category page", () => {
    expect(genRankHref("products-pets-beds")).toBe("https://www.genrank.com/en-us/c/products-pets-beds");
  });
});
