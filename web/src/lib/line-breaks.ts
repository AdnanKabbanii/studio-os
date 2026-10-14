type MdNode = { type: string; value?: string; children?: MdNode[] };

function breakLines(node: MdNode) {
  if (!node.children) return;
  const next: MdNode[] = [];
  for (const child of node.children) {
    if (child.type === "text" && child.value?.includes("\n")) {
      child.value.split(/\r?\n/).forEach((part, i) => {
        if (i > 0) next.push({ type: "break" });
        if (part) next.push({ type: "text", value: part });
      });
    } else {
      breakLines(child);
      next.push(child);
    }
  }
  node.children = next;
}

// In a chat a single line break is meant as one; plain Markdown would join the lines into one paragraph.
// Code is untouched: its text isn't a "text" node.
export function remarkLineBreaks() {
  return (tree: MdNode) => breakLines(tree);
}
