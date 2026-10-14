export type Segment = { text: string; cites?: number[] | undefined };

const marker = /⟦(\d+(?:,\d+)*)⟧/g;

const wordChar = /[\p{L}\p{N}]/u;
const blockMarker = /^[ \t]*(?:[-*+]|\d+[.)]|#{1,6}|>)(?:[ \t]+|$)/gm;
const wordlessTail = /[^\p{L}\p{N}]*$/u;
const wordlessHead = /^[^\p{L}\p{N}]*/u;

// List numbers and bullets between two cited lines are structure, not content.
function hasWords(text: string) {
  return wordChar.test(text.replace(blockMarker, ""));
}

function sameCites(a: readonly number[] | undefined, b: readonly number[] | undefined) {
  return !!a && !!b && a.length === b.length && a.every((n, i) => n === b[i]);
}

// A run of lines citing the same sources gets one marker, on its last line; a blank line ends a run.
// The marker goes before trailing whitespace, so it stays on the line it supports.
export function segmentsToMarkdown(segments: readonly Segment[]): string {
  return segments
    .map((s, i) => {
      if (!s.cites || s.cites.length === 0) return s.text;
      let gap = wordlessTail.exec(s.text)?.[0] ?? "";
      for (const next of segments.slice(i + 1)) {
        if (!hasWords(next.text)) {
          gap += next.text;
          continue;
        }
        gap += wordlessHead.exec(next.text)?.[0] ?? "";
        if (sameCites(s.cites, next.cites) && !gap.includes("\n\n")) return s.text;
        break;
      }
      const tag = `⟦${s.cites.join(",")}⟧`;
      const trailing = /\s*$/.exec(s.text)?.[0] ?? "";
      return s.text.slice(0, s.text.length - trailing.length) + tag + trailing;
    })
    .join("");
}

type MdNode = {
  type: string;
  value?: string;
  children?: MdNode[];
  data?: { hName?: string; hProperties?: Record<string, string> };
};

function split(value: string): MdNode[] {
  const out: MdNode[] = [];
  let last = 0;
  for (const match of value.matchAll(marker)) {
    const at = match.index;
    if (at > last) out.push({ type: "text", value: value.slice(last, at) });
    out.push({
      type: "citation",
      children: [],
      data: { hName: "sup", hProperties: { dataCites: match[1] ?? "" } },
    });
    last = at + match[0].length;
  }
  if (last < value.length) out.push({ type: "text", value: value.slice(last) });
  return out;
}

function walk(node: MdNode) {
  if (!node.children) return;
  const next: MdNode[] = [];
  for (const child of node.children) {
    if (child.type === "text" && child.value?.includes("⟦")) {
      next.push(...split(child.value));
    } else {
      walk(child);
      next.push(child);
    }
  }
  node.children = next;
}

// remarkCitations turns ⟦1,2⟧ markers into <sup data-cites="1,2">, leaving code untouched.
export function remarkCitations() {
  return (tree: MdNode) => walk(tree);
}

export function parseCites(value: unknown): number[] {
  if (typeof value !== "string") return [];
  return value
    .split(",")
    .map(Number)
    .filter((n) => Number.isInteger(n) && n > 0);
}
