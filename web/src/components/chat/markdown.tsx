import { FileText } from "lucide-react";
import {
  type ComponentProps,
  createContext,
  createElement,
  useContext,
  useId,
  useState,
} from "react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { type Citation, citationURL } from "../../api/chat";
import { useI18n } from "../../i18n";
import { parseCites, remarkCitations } from "../../lib/citations";
import { cn } from "../../lib/cn";
import { remarkLineBreaks } from "../../lib/line-breaks";

const CitationsContext = createContext<readonly Citation[]>([]);

export function useLocation() {
  const { t } = useI18n();
  return (c: Citation) => {
    if (!c.start_page) return undefined;
    const unit = c.unit ?? "page";
    if (unit === "page" && c.end_page && c.end_page !== c.start_page) {
      return t("chat.source.pages", { from: c.start_page, to: c.end_page });
    }
    return t(`chat.source.${unit}` as const, { n: c.start_page });
  };
}

function CitationChip({ n }: { n: number }) {
  const citations = useContext(CitationsContext);
  const citation = citations.find((c) => c.n === n);
  const [open, setOpen] = useState(false);
  const id = useId();
  const location = useLocation();
  const { t } = useI18n();
  if (!citation) return null;
  const where = location(citation);
  const url = citationURL(citation);
  return (
    <span className="relative inline-block align-baseline">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        aria-label={`${citation.title}${where ? `, ${where}` : ""}`}
        onClick={() => setOpen((v) => !v)}
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
        onBlur={() => setOpen(false)}
        className="mx-0.5 inline-flex h-[18px] min-w-[18px] -translate-y-px items-center justify-center rounded-full bg-recessed px-1 font-mono text-[11px] leading-none text-fg-secondary tabular-nums shadow-[inset_0_0_0_1px_var(--line)] outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
      >
        {n}
      </button>
      {open ? (
        <span
          id={id}
          role="tooltip"
          className="absolute start-1/2 top-full z-30 mt-1.5 flex w-72 max-w-[80vw] -translate-x-1/2 flex-col gap-1.5 rounded-lg bg-surface p-3 text-start text-[13px] leading-5 shadow-[0_0_0_1px_var(--line),0_10px_28px_var(--shade)] rtl:translate-x-1/2"
        >
          <span className="flex items-center gap-1.5 font-medium text-fg">
            <FileText aria-hidden className="size-3.5 shrink-0 text-fg-muted" />
            <span className="truncate">{citation.title}</span>
          </span>
          {where ? <span className="text-[12px] text-fg-secondary">{where}</span> : null}
          {citation.cited_text ? (
            <span className="line-clamp-4 text-fg-secondary italic" dir="auto">
              “{citation.cited_text.trim()}”
            </span>
          ) : null}
          {url ? (
            <a
              href={url}
              target="_blank"
              rel="noopener"
              className="self-start text-[12px] text-accent underline-offset-2 hover:underline"
            >
              {t("chat.source.open")}
            </a>
          ) : null}
        </span>
      ) : null}
    </span>
  );
}

function Sup(props: ComponentProps<"sup"> & { "data-cites"?: string }) {
  const cites = parseCites(props["data-cites"]);
  if (cites.length === 0) return <sup>{props.children}</sup>;
  return (
    <>
      {cites.map((n) => (
        <CitationChip key={n} n={n} />
      ))}
    </>
  );
}

type HastNode = { type: string; value?: string; children?: HastNode[] };

const rtlLetter = /[\p{Script=Arabic}\p{Script=Hebrew}\p{Script=Syriac}\p{Script=Thaana}]/u;

function firstLetter(node: HastNode | undefined): string | undefined {
  if (!node) return undefined;
  if (node.type === "text") return node.value?.match(/\p{L}/u)?.[0];
  for (const child of node.children ?? []) {
    const letter = firstLetter(child);
    if (letter) return letter;
  }
  return undefined;
}

// Answers often move between English and Arabic (a bilingual email draft), so each block reads in
// the direction of its own first letter rather than the whole answer's.
function directionOf(node: HastNode | undefined): "rtl" | "ltr" | undefined {
  const letter = firstLetter(node);
  if (!letter) return undefined;
  return rtlLetter.test(letter) ? "rtl" : "ltr";
}

const blockTags = ["p", "li", "ul", "ol", "h1", "h2", "h3", "h4", "blockquote", "table"] as const;
type BlockTag = (typeof blockTags)[number];

function directed(tag: BlockTag) {
  return ({ node, ...props }: ComponentProps<BlockTag> & { node?: HastNode }) =>
    createElement(tag, { ...props, dir: directionOf(node) });
}

const components = {
  ...Object.fromEntries(blockTags.map((tag) => [tag, directed(tag)])),
  sup: Sup,
  a: ({ node: _node, ...props }: ComponentProps<"a"> & { node?: unknown }) => (
    <a {...props} target="_blank" rel="noopener noreferrer" />
  ),
};

export function Markdown({
  text,
  citations = [],
  className,
}: {
  text: string;
  citations?: readonly Citation[];
  className?: string;
}) {
  return (
    <CitationsContext value={citations}>
      <div className={cn("markdown", className)} dir="auto">
        <ReactMarkdown
          remarkPlugins={[remarkGfm, remarkCitations, remarkLineBreaks]}
          disallowedElements={["img"]}
          unwrapDisallowed
          components={components}
        >
          {text}
        </ReactMarkdown>
      </div>
    </CitationsContext>
  );
}

export function Sources({ citations }: { citations: readonly Citation[] }) {
  const { t } = useI18n();
  const location = useLocation();
  const seen = new Set<string>();
  const unique = citations.filter((c) => {
    const key = `${c.title}|${c.start_page ?? ""}`;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
  if (unique.length === 0) return null;
  return (
    <div className="mt-4 flex flex-col gap-2">
      <span className="text-[12px] text-fg-muted">{t("chat.sources")}</span>
      <ol className="flex flex-wrap gap-2">
        {unique.map((c) => {
          const url = citationURL(c);
          const where = location(c);
          const body = (
            <>
              <span className="font-mono text-[11px] text-fg-muted tabular-nums">{c.n}</span>
              <span className="max-w-56 truncate">{c.title}</span>
              {where ? <span className="text-fg-muted">· {where}</span> : null}
            </>
          );
          const chip =
            "inline-flex h-7 items-center gap-1.5 rounded-full bg-surface px-2.5 text-[12px] text-fg-secondary shadow-border outline-none";
          return (
            <li key={`${c.n}`}>
              {url ? (
                <a
                  href={url}
                  target="_blank"
                  rel="noopener"
                  className={cn(chip, "hover:bg-hover hover:text-fg focus-visible:shadow-focus")}
                >
                  {body}
                </a>
              ) : (
                <span className={chip}>{body}</span>
              )}
            </li>
          );
        })}
      </ol>
    </div>
  );
}
