import { describe, expect, it } from "vitest";
import { ar } from "./ar";
import { en, type MessageKey } from "./en";
import { translate } from "./index";

const placeholders = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();

describe("translations", () => {
  it("has a non-empty Arabic string for every key", () => {
    for (const key of Object.keys(en) as MessageKey[]) {
      expect(ar[key].trim(), key).not.toBe("");
    }
  });

  it("keeps the same placeholders in both languages", () => {
    for (const key of Object.keys(en) as MessageKey[]) {
      expect(placeholders(ar[key]), key).toEqual(placeholders(en[key]));
    }
  });

  it("interpolates variables", () => {
    expect(translate("en", "project.phaseOf", { n: 2, total: 9 })).toBe("Phase 2 of 9");
    expect(translate("ar", "project.phaseOf", { n: 2, total: 9 })).toBe("المرحلة 2 من 9");
  });
});
