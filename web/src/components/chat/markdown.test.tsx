import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Markdown } from "./markdown";

describe("Markdown", () => {
  it("gives each block the direction of its own language", () => {
    const { container } = render(
      <Markdown
        text={
          "**English** draft below.\n\n- Client name\n- Dates\n\n## العربية\n\nالسيد/ة **Ahmed** المحترم\n\n1. بيانات الشركة\n2. التواريخ\n\n`PRJ-2026-018`"
        }
      />,
    );
    const dirs = [...container.querySelectorAll("p, ul, ol, li, h2")].map(
      (el) => `${el.tagName.toLowerCase()}:${el.getAttribute("dir") ?? "-"}`,
    );
    expect(dirs).toEqual([
      "p:ltr",
      "ul:ltr",
      "li:ltr",
      "li:ltr",
      "h2:rtl",
      "p:rtl",
      "ol:rtl",
      "li:rtl",
      "li:rtl",
      "p:ltr",
    ]);
  });

  it("leaves blocks without letters to inherit their direction", () => {
    const { container } = render(<Markdown text={"42 — 7%"} />);
    expect(container.querySelector("p")?.hasAttribute("dir")).toBe(false);
  });
});

describe("line breaks", () => {
  it("keeps a single line break as a break, but not inside code", () => {
    const { container } = render(
      <Markdown text={"**Client name**\n**Dates**\n\n```\na\nb\n```"} />,
    );
    expect(container.querySelectorAll("p br")).toHaveLength(1);
    expect(container.querySelector("pre")?.textContent).toBe("a\nb\n");
  });
});
