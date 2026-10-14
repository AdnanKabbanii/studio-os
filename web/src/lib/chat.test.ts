import { describe, expect, it } from "vitest";
import { parseEvent, readEvents } from "../api/sse";
import { groupChats, groupKey } from "./chat-groups";
import { parseCites, remarkCitations, segmentsToMarkdown } from "./citations";
import { closeOpenMarks } from "./streaming";

describe("streaming text", () => {
  it("closes marks the answer hasn't finished yet", () => {
    expect(closeOpenMarks("**المرحلة")).toBe("**المرحلة**");
    expect(closeOpenMarks("Done. **")).toBe("Done. ");
    expect(closeOpenMarks("Use `PRJ-")).toBe("Use `PRJ-`");
    expect(closeOpenMarks("```json\n{")).toBe("```json\n{\n```");
    expect(closeOpenMarks("**a** and `**` stay")).toBe("**a** and `**` stay");
    expect(closeOpenMarks("```\n**\n```\nok")).toBe("```\n**\n```\nok");
  });
});

describe("server-sent events", () => {
  it("parses named events and ignores comments", () => {
    expect(parseEvent('event: delta\ndata: {"text":"Hi"}')).toEqual({
      event: "delta",
      data: '{"text":"Hi"}',
    });
    expect(parseEvent(": thinking")).toBeNull();
    expect(parseEvent('data: {"a":1}')).toEqual({ event: "message", data: '{"a":1}' });
  });

  it("reassembles events split across network chunks", async () => {
    const chunks = [
      'event: delta\ndata: {"te',
      'xt":"po"}\n\nevent: delta\r\n',
      'data: {"text":"ng"}\r\n\r\n: ping\n\n',
    ];
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        for (const c of chunks) controller.enqueue(new TextEncoder().encode(c));
        controller.close();
      },
    });
    const events = [];
    for await (const e of readEvents(body)) events.push(e);
    expect(events).toEqual([
      { event: "delta", data: '{"text":"po"}' },
      { event: "delta", data: '{"text":"ng"}' },
    ]);
  });
});

describe("citations", () => {
  it("puts markers after the cited text, before line breaks", () => {
    const md = segmentsToMarkdown([
      { text: "- Dimensions\n", cites: [1] },
      { text: "- Budget", cites: [1, 2] },
      { text: "\n\nDone." },
    ]);
    expect(md).toBe("- Dimensions⟦1⟧\n- Budget⟦1,2⟧\n\nDone.");
  });

  it("marks a run of lines with the same sources once, at its end", () => {
    const md = segmentsToMarkdown([
      { text: "Needs:\n\n- Client", cites: [1] },
      { text: "\n- " },
      { text: "Dates", cites: [1] },
      { text: "\n- " },
      { text: "Budget", cites: [2] },
      { text: "\n\nStorage 5%", cites: [2] },
    ]);
    expect(md).toBe("Needs:\n\n- Client\n- Dates⟦1⟧\n- Budget⟦2⟧\n\nStorage 5%⟦2⟧");
  });

  it("treats list numbers between cited items as structure", () => {
    const md = segmentsToMarkdown([
      { text: "States:", cites: [1] },
      { text: "\n\n1. " },
      { text: "Client", cites: [1] },
      { text: "\n2. " },
      { text: "Dates", cites: [1] },
      { text: "\n\n## 3 zones\n\n" },
      { text: "Storage", cites: [1] },
    ]);
    expect(md).toBe("States:⟦1⟧\n\n1. Client\n2. Dates⟦1⟧\n\n## 3 zones\n\nStorage⟦1⟧");
  });

  it("turns markers into citation nodes but leaves code alone", () => {
    const tree = {
      type: "root",
      children: [
        {
          type: "paragraph",
          children: [
            { type: "text", value: "Size⟦1⟧ and budget⟦2,3⟧." },
            { type: "inlineCode", value: "⟦9⟧" },
          ],
        },
      ],
    };
    remarkCitations()(tree);
    const para = tree.children[0];
    expect(para?.children.map((c) => c.type)).toEqual([
      "text",
      "citation",
      "text",
      "citation",
      "text",
      "inlineCode",
    ]);
    expect(parseCites("2,3")).toEqual([2, 3]);
    expect(parseCites("x,0,4")).toEqual([4]);
  });
});

describe("chat history groups", () => {
  const now = new Date("2026-10-03T09:00:00Z");
  const at = (iso: string, pinned = false) => ({ pinned, last_message_at: iso });

  it("groups by the organisation's day", () => {
    const zone = "Etc/GMT-3";
    expect(groupKey(at("2026-10-02T21:30:00Z"), now, zone)).toBe("today");
    expect(groupKey(at("2026-10-02T20:30:00Z"), now, zone)).toBe("yesterday");
    expect(groupKey(at("2026-09-29T10:00:00Z"), now, zone)).toBe("week");
    expect(groupKey(at("2026-09-10T10:00:00Z"), now, zone)).toBe("month");
    expect(groupKey(at("2026-06-10T10:00:00Z"), now, zone)).toBe("older:2026-06");
    expect(groupKey(at("2026-06-10T10:00:00Z", true), now, zone)).toBe("pinned");
  });

  it("puts pinned chats first", () => {
    const groups = groupChats([at("2026-10-03T08:00:00Z"), at("2026-01-01T08:00:00Z", true)], now);
    expect(groups.map((g) => g.key)).toEqual(["pinned", "today"]);
  });
});
