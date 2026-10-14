import { ArrowUp, FileText, LoaderCircle, Paperclip, Square, X } from "lucide-react";
import {
  type ClipboardEvent,
  type DragEvent,
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import type { ChatAttachment } from "../../api/chat";
import { useUploadAttachment } from "../../api/chat";
import { errorCode } from "../../api/client";
import { useI18n } from "../../i18n";
import { cn } from "../../lib/cn";
import { maxUploadBytes } from "../documents";

const accept = ".pdf,.docx,.xlsx,.pptx,.png,.jpg,.jpeg,.webp,.txt,.csv,.dwg,.dxf";
const maxFiles = 10;

type Pending = {
  key: string;
  file: File;
  status: "uploading" | "ready" | "failed";
  attachment?: ChatAttachment;
};

export type ComposerSubmit = { content: string; attachmentIds: string[] };

export function Composer({
  onSubmit,
  onStop,
  busy = false,
  sending = false,
  autoFocus = false,
  placeholder,
  prefill,
  footer,
}: {
  onSubmit: (message: ComposerSubmit) => Promise<boolean>;
  onStop?: () => void;
  busy?: boolean;
  sending?: boolean;
  autoFocus?: boolean;
  placeholder: string;
  prefill?: { text: string; at: number } | undefined;
  footer?: ReactNode;
}) {
  const { t, formatBytes } = useI18n();
  const [text, setText] = useState("");
  const [files, setFiles] = useState<Pending[]>([]);
  const [dragging, setDragging] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const upload = useUploadAttachment();
  const id = useId();

  // On touch screens focusing would open the keyboard over the page before anyone asked to type.
  useEffect(() => {
    if (autoFocus && window.matchMedia("(pointer: fine)").matches) {
      input.current?.focus({ preventScroll: true });
    }
  }, [autoFocus]);

  useEffect(() => {
    if (!prefill) return;
    setText(prefill.text);
    input.current?.focus();
  }, [prefill]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: the box re-measures whenever the text changes
  useEffect(() => {
    const el = input.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 240)}px`;
  }, [text]);

  const add = (list: FileList | File[]) => {
    const incoming = [...list].slice(0, Math.max(0, maxFiles - files.length));
    for (const file of incoming) {
      const key = `${file.name}-${file.size}-${crypto.randomUUID()}`;
      if (file.size > maxUploadBytes) {
        setNotice(t("documents.tooLarge"));
        continue;
      }
      setFiles((all) => [...all, { key, file, status: "uploading" }]);
      upload
        .mutateAsync(file)
        .then((attachment) =>
          setFiles((all) =>
            all.map((p) => (p.key === key ? { ...p, status: "ready", attachment } : p)),
          ),
        )
        .catch((err: unknown) => {
          setNotice(
            errorCode(err) === "invalid_file"
              ? t("error.invalid_file")
              : t("composer.uploadFailed"),
          );
          setFiles((all) => all.map((p) => (p.key === key ? { ...p, status: "failed" } : p)));
        });
    }
  };

  const uploading = files.some((f) => f.status === "uploading");
  const ready = files.filter((f) => f.status === "ready" && f.attachment);
  const canSend = !busy && !sending && !uploading && (text.trim() !== "" || ready.length > 0);

  const submit = async (event?: FormEvent) => {
    event?.preventDefault();
    if (!canSend) return;
    const ok = await onSubmit({
      content: text.trim(),
      attachmentIds: ready.flatMap((f) => (f.attachment ? [f.attachment.id] : [])),
    });
    if (ok) {
      setText("");
      setFiles([]);
      setNotice(null);
    }
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void submit();
    }
  };

  const onPaste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    if (e.clipboardData.files.length > 0) {
      e.preventDefault();
      add(e.clipboardData.files);
    }
  };

  const onDrop = (e: DragEvent<HTMLFormElement>) => {
    e.preventDefault();
    setDragging(false);
    if (e.dataTransfer.files.length > 0) add(e.dataTransfer.files);
  };

  return (
    <form
      onSubmit={submit}
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={onDrop}
      className={cn(
        "relative flex flex-col gap-2 rounded-2xl bg-surface p-3 shadow-[0_0_0_1px_var(--line),0_4px_16px_var(--shade)] transition-shadow duration-150 focus-within:shadow-[0_0_0_1px_var(--fg-muted),0_4px_16px_var(--shade)]",
        dragging && "shadow-[0_0_0_2px_var(--accent),0_4px_16px_var(--shade)]",
      )}
    >
      {dragging ? (
        <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-2xl bg-surface/90 text-[14px] text-fg-secondary">
          {t("composer.drop")}
        </div>
      ) : null}

      {files.length > 0 ? (
        <ul className="flex flex-wrap gap-2">
          {files.map((f) => {
            const unreadable =
              f.attachment &&
              f.attachment.text_status !== "extracted" &&
              !f.attachment.mime_type.startsWith("image/");
            return (
              <li
                key={f.key}
                className="flex h-9 max-w-64 items-center gap-2 rounded-lg bg-recessed ps-2.5 pe-1 text-[13px] shadow-[inset_0_0_0_1px_var(--line-soft)]"
                title={unreadable ? t("composer.unreadable") : undefined}
              >
                {f.status === "uploading" ? (
                  <LoaderCircle
                    aria-label={t("composer.uploading")}
                    className="size-4 shrink-0 text-fg-muted motion-safe:animate-spin"
                  />
                ) : (
                  <FileText
                    aria-hidden
                    className={cn(
                      "size-4 shrink-0",
                      f.status === "failed" || unreadable ? "text-fg-muted" : "text-fg-secondary",
                    )}
                  />
                )}
                <span className="flex min-w-0 flex-col leading-4">
                  <bdi
                    className={cn(
                      "truncate",
                      f.status === "failed" && "text-fg-muted line-through",
                    )}
                  >
                    {f.file.name}
                  </bdi>
                  <span className="text-[11px] text-fg-muted">
                    {f.status === "failed"
                      ? t("composer.uploadFailed")
                      : unreadable
                        ? t("composer.unreadable")
                        : formatBytes(f.file.size)}
                  </span>
                </span>
                <button
                  type="button"
                  aria-label={t("composer.removeFile", { name: f.file.name })}
                  onClick={() => setFiles((all) => all.filter((p) => p.key !== f.key))}
                  className="flex size-6 shrink-0 items-center justify-center rounded-md text-fg-muted outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
                >
                  <X aria-hidden className="size-3.5" />
                </button>
              </li>
            );
          })}
        </ul>
      ) : null}

      <label htmlFor={`${id}-input`} className="sr-only">
        {t("composer.label")}
      </label>
      <textarea
        id={`${id}-input`}
        ref={input}
        rows={1}
        dir="auto"
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={onKeyDown}
        onPaste={onPaste}
        placeholder={placeholder}
        className="max-h-60 min-h-6 w-full resize-none bg-transparent px-1.5 text-[15px] leading-6 text-fg outline-none placeholder:text-fg-muted"
      />

      {notice ? (
        <p role="alert" className="px-1.5 text-[12px] text-fg-secondary">
          {notice}
        </p>
      ) : null}

      <div className="flex items-center gap-2">
        <input
          ref={picker}
          type="file"
          multiple
          accept={accept}
          className="sr-only"
          tabIndex={-1}
          aria-hidden
          onChange={(e) => {
            if (e.target.files) add(e.target.files);
            e.target.value = "";
          }}
        />
        <button
          type="button"
          aria-label={t("composer.attach")}
          title={t("composer.attach")}
          onClick={() => picker.current?.click()}
          className="flex size-8 items-center justify-center rounded-lg text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
        >
          <Paperclip aria-hidden className="size-4" />
        </button>
        <div className="flex min-w-0 flex-1 items-center gap-2">{footer}</div>
        {busy ? (
          <button
            type="button"
            onClick={onStop}
            aria-label={t("composer.stop")}
            title={t("composer.stop")}
            className="flex size-8 items-center justify-center rounded-full bg-fg text-background outline-none hover:bg-fg-hover focus-visible:shadow-focus"
          >
            <Square aria-hidden className="size-3 fill-current" />
          </button>
        ) : (
          <button
            type="submit"
            disabled={!canSend}
            aria-label={t("composer.send")}
            title={t("composer.send")}
            className="flex size-8 items-center justify-center rounded-full bg-fg text-background outline-none hover:bg-fg-hover focus-visible:shadow-focus disabled:bg-recessed disabled:text-fg-muted"
          >
            {sending ? (
              <LoaderCircle aria-hidden className="size-4 motion-safe:animate-spin" />
            ) : (
              <ArrowUp aria-hidden className="size-4" />
            )}
          </button>
        )}
      </div>
    </form>
  );
}
