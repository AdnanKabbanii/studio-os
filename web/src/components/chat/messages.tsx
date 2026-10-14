import { Check, Copy, FileText, RotateCcw, ThumbsDown, ThumbsUp } from "lucide-react";
import * as m from "motion/react-m";
import { type FormEvent, useState } from "react";
import { attachmentURL, type ChatMessage, useRateMessage } from "../../api/chat";
import { isMessageKey, useI18n } from "../../i18n";
import { segmentsToMarkdown } from "../../lib/citations";
import { cn } from "../../lib/cn";
import { ease } from "../../lib/motion";
import { closeOpenMarks } from "../../lib/streaming";
import { StatusDot } from "../ui/status";
import { Markdown, Sources } from "./markdown";

function Mark({ pulse = false }: { pulse?: boolean }) {
  return (
    <span
      aria-hidden
      className={cn(
        "flex size-7 shrink-0 items-center justify-center rounded-lg bg-fg font-mono text-[10px] font-semibold text-background",
        pulse && "motion-safe:animate-pulse",
      )}
    >
      SO
    </span>
  );
}

export function UserMessage({ message }: { message: ChatMessage }) {
  const { formatBytes } = useI18n();
  return (
    <m.li
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.25, ease }}
      className="flex flex-col items-end gap-2"
    >
      {message.attachments.length > 0 ? (
        <ul className="flex max-w-[85%] flex-wrap justify-end gap-2">
          {message.attachments.map((a) => (
            <li key={a.id}>
              <a
                href={attachmentURL(a.id, true)}
                target="_blank"
                rel="noopener"
                className="flex h-10 max-w-64 items-center gap-2 rounded-lg bg-surface px-3 text-[13px] shadow-border outline-none hover:bg-hover focus-visible:shadow-focus"
              >
                <FileText aria-hidden className="size-4 shrink-0 text-fg-secondary" />
                <span className="flex min-w-0 flex-col leading-4">
                  <bdi className="truncate">{a.filename}</bdi>
                  <span className="text-[11px] text-fg-muted">{formatBytes(a.size_bytes)}</span>
                </span>
              </a>
            </li>
          ))}
        </ul>
      ) : null}
      {message.content ? (
        <div
          dir="auto"
          className="max-w-[85%] rounded-2xl bg-recessed px-4 py-2.5 text-[15px] leading-6 break-words whitespace-pre-wrap"
        >
          {message.content}
        </div>
      ) : null}
    </m.li>
  );
}

function statusKey(message: ChatMessage) {
  if (message.status === "stopped") return "chat.status.stopped" as const;
  if (message.status === "failed" && message.error_code === "truncated")
    return "chat.status.truncated" as const;
  if (message.status === "failed") return "chat.status.failed" as const;
  return null;
}

export function AssistantMessage({
  message,
  conversationId,
}: {
  message: ChatMessage;
  conversationId: string;
}) {
  const { t } = useI18n();
  const markdown =
    message.segments.length > 0 ? segmentsToMarkdown(message.segments) : message.content;
  const status = statusKey(message);
  return (
    <li className="flex gap-3">
      <Mark />
      <div className="flex min-w-0 flex-1 flex-col pt-0.5">
        <Markdown text={markdown} citations={message.citations} />
        {status ? (
          <p className="mt-3 flex items-center gap-2 text-[13px] text-fg-secondary">
            <StatusDot tone={message.status === "stopped" ? "gray" : "orange"} />
            {t(status)}
          </p>
        ) : null}
        <Sources citations={message.citations} />
        <Actions message={message} conversationId={conversationId} />
      </div>
    </li>
  );
}

function Actions({ message, conversationId }: { message: ChatMessage; conversationId: string }) {
  const { t } = useI18n();
  const rate = useRateMessage(conversationId);
  const [copied, setCopied] = useState(false);
  const [asking, setAsking] = useState(false);
  const [thanks, setThanks] = useState(false);
  const rating = message.feedback?.rating;

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(message.content);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      setCopied(false);
    }
  };

  const sendComment = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const comment = String(new FormData(e.currentTarget).get("comment") ?? "").trim();
    rate.mutate(
      { id: message.id, rating: "down", ...(comment ? { comment } : {}) },
      {
        onSuccess: () => {
          setAsking(false);
          setThanks(true);
        },
      },
    );
  };

  const button =
    "flex size-7 items-center justify-center rounded-md text-fg-muted outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus aria-pressed:text-fg [&_svg]:size-3.5";
  return (
    <div className="mt-3 flex flex-col gap-2">
      <div className="flex items-center gap-0.5">
        <button
          type="button"
          onClick={copy}
          aria-label={copied ? t("chat.copied") : t("chat.copy")}
          title={t("chat.copy")}
          className={button}
        >
          {copied ? <Check aria-hidden /> : <Copy aria-hidden />}
        </button>
        <button
          type="button"
          aria-pressed={rating === "up"}
          aria-label={t("chat.good")}
          title={t("chat.good")}
          onClick={() => {
            setAsking(false);
            rate.mutate({ id: message.id, rating: "up" });
          }}
          className={button}
        >
          <ThumbsUp aria-hidden className={cn(rating === "up" && "fill-current")} />
        </button>
        <button
          type="button"
          aria-pressed={rating === "down"}
          aria-label={t("chat.bad")}
          title={t("chat.bad")}
          onClick={() => {
            setThanks(false);
            setAsking(true);
            rate.mutate({ id: message.id, rating: "down" });
          }}
          className={button}
        >
          <ThumbsDown aria-hidden className={cn(rating === "down" && "fill-current")} />
        </button>
        {thanks ? (
          <span className="ms-2 text-[12px] text-fg-muted">{t("chat.feedbackThanks")}</span>
        ) : null}
      </div>
      {asking ? (
        <form
          onSubmit={sendComment}
          className="flex max-w-xl flex-col gap-2 rounded-lg bg-surface p-3 shadow-border"
        >
          <label htmlFor={`fb-${message.id}`} className="text-[13px] text-fg-secondary">
            {t("chat.feedbackPrompt")}
          </label>
          <textarea
            id={`fb-${message.id}`}
            name="comment"
            rows={2}
            maxLength={2000}
            dir="auto"
            className="w-full resize-none rounded-md bg-background px-2.5 py-2 text-[14px] shadow-border outline-none focus-visible:shadow-focus"
          />
          <div className="flex justify-end">
            <button
              type="submit"
              disabled={rate.isPending}
              className="h-8 rounded-md bg-fg px-3 text-[13px] font-medium text-background outline-none hover:bg-fg-hover focus-visible:shadow-focus disabled:bg-recessed disabled:text-fg-muted"
            >
              {t("chat.feedbackSend")}
            </button>
          </div>
        </form>
      ) : null}
    </div>
  );
}

export function StreamingMessage({ text }: { text: string }) {
  const { t } = useI18n();
  return (
    <li className="flex gap-3" aria-live="polite" aria-busy="true">
      <Mark pulse={text === ""} />
      <div className="flex min-w-0 flex-1 flex-col pt-0.5">
        {text === "" ? (
          <span className="flex h-7 items-center gap-1.5 text-[14px] text-fg-secondary">
            <span>{t("chat.thinking")}</span>
            <span aria-hidden className="flex gap-0.5">
              {[0, 1, 2].map((i) => (
                <m.span
                  key={i}
                  className="size-1 rounded-full bg-fg-muted"
                  animate={{ opacity: [0.25, 1, 0.25] }}
                  transition={{ duration: 1.2, repeat: Number.POSITIVE_INFINITY, delay: i * 0.18 }}
                />
              ))}
            </span>
          </span>
        ) : (
          <Markdown text={closeOpenMarks(text)} />
        )}
      </div>
    </li>
  );
}

export function ReplyError({
  code,
  onRetry,
}: {
  code: string;
  onRetry?: (() => void) | undefined;
}) {
  const { t } = useI18n();
  const key = `chat.error.${code}`;
  return (
    <li className="flex gap-3">
      <Mark />
      <div
        role="alert"
        className="flex flex-1 flex-wrap items-center gap-3 rounded-lg bg-surface px-4 py-3 text-[14px] shadow-border"
      >
        <StatusDot tone="red" />
        <span className="flex-1">{isMessageKey(key) ? t(key) : t("chat.error.default")}</span>
        {onRetry ? (
          <button
            type="button"
            onClick={onRetry}
            className="flex h-8 items-center gap-1.5 rounded-md px-3 text-[13px] font-medium shadow-border outline-none hover:bg-hover focus-visible:shadow-focus"
          >
            <RotateCcw aria-hidden className="size-3.5" />
            {t("chat.error.retry")}
          </button>
        ) : null}
      </div>
    </li>
  );
}
