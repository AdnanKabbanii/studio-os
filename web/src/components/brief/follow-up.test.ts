import { describe, expect, it } from "vitest";
import type { BriefItem } from "../../api/brief";
import { followUpEmail } from "./follow-up";

const item = (key: string, en: string, ar: string): BriefItem => ({
  key,
  label: { en: key, ar: key },
  asks: "client",
  found: "missing",
  status: "missing",
  value: "",
  note: "",
  question_en: en,
  question_ar: ar,
  evidence: [],
});

describe("follow-up email", () => {
  const items = [
    item("budget", "What is the budget?", "ما الميزانية؟"),
    item("dates", "What are the dates?", "ما التواريخ؟"),
  ];

  it("numbers the stored questions in the chosen language", () => {
    expect(followUpEmail(items, "en")).toBe(
      "Dear [name],\n\nThank you for the brief. Before we start on the design, could you help us with the following?\n\n1. What is the budget?\n2. What are the dates?\n\nKind regards,\n[Your name]",
    );
    const ar = followUpEmail(items, "ar");
    expect(ar.startsWith("السادة الكرام،")).toBe(true);
    expect(ar).toContain("1. ما الميزانية؟\n2. ما التواريخ؟");
    expect(ar).not.toContain("What is");
  });
});
