// An answer still arriving can stop inside **bold**, `code` or a code block. Closing them for display
// keeps stray markers off the screen; the saved answer is rendered from the full text.
export function closeOpenMarks(text: string): string {
  if ((text.match(/^```/gm) ?? []).length % 2 === 1) return `${text}\n\`\`\``;
  const prose = text.replace(/```[\s\S]*?```/g, "");
  let out = text;
  if ((prose.match(/`/g) ?? []).length % 2 === 1) out += "`";
  if ((prose.replace(/`[^`]*`/g, "").match(/\*\*/g) ?? []).length % 2 === 1) {
    out = out.endsWith("**") ? out.slice(0, -2) : `${out}**`;
  }
  return out;
}
