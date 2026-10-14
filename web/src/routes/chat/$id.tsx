import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { Archive, Bot, MoreHorizontal, Pencil, Pin, PinOff } from "lucide-react";
import { type FormEvent, useEffect, useState } from "react";
import {
  useArchiveConversation,
  useConversation,
  useSendMessage,
  useUpdateConversation,
} from "../../api/chat";
import { Composer, type ComposerSubmit } from "../../components/chat/composer";
import {
  AssistantMessage,
  ReplyError,
  StreamingMessage,
  UserMessage,
} from "../../components/chat/messages";
import {
  clearReplyError,
  startReply,
  stopReply,
  useReplyState,
} from "../../components/chat/reply-store";
import { SpendingNotice } from "../../components/chat/spending-notice";
import { EmptyState, FormError } from "../../components/states";
import { useToast } from "../../components/toast";
import { buttonVariants } from "../../components/ui/button";
import { Loading, Skeleton } from "../../components/ui/layout";
import { Menu } from "../../components/ui/menu";
import { Code } from "../../components/ui/status";
import { useI18n } from "../../i18n";

export const Route = createFileRoute("/chat/$id")({
  component: ChatPage,
});

// Follow new text only while the reader is already near the bottom.
function nearBottom() {
  const main = document.getElementById("main");
  return !main || main.scrollHeight - main.scrollTop - main.clientHeight < 200;
}

// Scrolls the page itself, not an element into view: the sticky composer would cover the last lines.
function scrollToEnd() {
  const main = document.getElementById("main");
  main?.scrollTo({ top: main.scrollHeight });
}

function ChatPage() {
  const { id } = Route.useParams();
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const toast = useToast();
  const conv = useConversation(id);
  const reply = useReplyState(id);
  const send = useSendMessage();
  const update = useUpdateConversation();
  const archive = useArchiveConversation();
  const [renaming, setRenaming] = useState(false);
  const [sendError, setSendError] = useState<unknown>(null);
  const streaming = reply.status !== "idle";
  const messages = conv.data?.messages ?? [];
  const lastIsQuestion = messages.at(-1)?.role === "user";
  const streamedLength = reply.status === "idle" ? 0 : reply.text.length;

  useEffect(() => {
    if (conv.isSuccess) scrollToEnd();
  }, [conv.isSuccess]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: follow each new message and each streamed chunk
  useEffect(() => {
    if (nearBottom()) scrollToEnd();
  }, [messages.length, streamedLength]);

  const submit = async ({ content, attachmentIds }: ComposerSubmit) => {
    setSendError(null);
    clearReplyError(id);
    try {
      await send.mutateAsync({
        conversation_id: id,
        content,
        ...(attachmentIds.length > 0 ? { attachment_ids: attachmentIds } : {}),
      });
      requestAnimationFrame(scrollToEnd);
      void startReply(id, queryClient);
      return true;
    } catch (err) {
      setSendError(err);
      return false;
    }
  };

  const rename = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const title = String(new FormData(e.currentTarget).get("title") ?? "").trim();
    setRenaming(false);
    if (title) update.mutate({ id, title });
  };

  if (conv.isError) {
    return (
      <div className="mx-auto max-w-[780px] px-4 py-16">
        <EmptyState
          title={t("chat.notFound")}
          action={
            <Link to="/" className={buttonVariants({ variant: "primary", size: "sm" })}>
              {t("chat.backHome")}
            </Link>
          }
        />
      </div>
    );
  }

  const title = conv.data?.title ?? t("chat.untitled");
  return (
    <div className="flex min-h-full flex-col">
      <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center gap-3 bg-background/85 px-4 backdrop-blur-xl sm:px-6">
        {renaming ? (
          <form onSubmit={rename} className="flex-1">
            <label htmlFor="chat-title" className="sr-only">
              {t("chat.renameLabel")}
            </label>
            <input
              id="chat-title"
              name="title"
              defaultValue={conv.data?.title ?? ""}
              maxLength={200}
              dir="auto"
              // biome-ignore lint/a11y/noAutofocus: renaming was just requested from the menu
              autoFocus
              onBlur={(e) => e.currentTarget.form?.requestSubmit()}
              onKeyDown={(e) => {
                if (e.key === "Escape") setRenaming(false);
              }}
              className="h-8 w-full max-w-md rounded-md bg-surface px-2 text-[15px] font-medium shadow-focus outline-none"
            />
          </form>
        ) : (
          <h1 className="min-w-0 truncate text-[15px] font-medium" dir="auto">
            {conv.isPending ? <Skeleton className="h-4 w-48" /> : title}
          </h1>
        )}
        {conv.data?.project_code ? (
          <Link
            to="/projects/$code"
            params={{ code: conv.data.project_code }}
            className="shrink-0 rounded-full bg-recessed px-2.5 py-1 text-[12px] text-fg-secondary outline-none hover:text-fg focus-visible:shadow-focus"
          >
            <Code className="text-[12px]">{conv.data.project_code}</Code>
          </Link>
        ) : null}
        {conv.data?.assistant ? (
          <Link
            to="/assistants/$id"
            params={{ id: conv.data.assistant.id }}
            title={t("chat.assistantLink")}
            className="flex min-w-0 shrink-0 items-center gap-1.5 rounded-full bg-recessed px-2.5 py-1 text-[12px] text-fg-secondary outline-none hover:text-fg focus-visible:shadow-focus"
          >
            <Bot aria-hidden className="size-3.5 shrink-0" />
            <bdi className="max-w-28 truncate sm:max-w-40">{conv.data.assistant.name}</bdi>
          </Link>
        ) : null}
        <span className="flex-1" />
        {conv.data ? (
          <Menu
            label={t("chat.menu")}
            trigger={<MoreHorizontal aria-hidden className="size-4" />}
            triggerClassName="size-8"
            items={[
              {
                label: t("chat.rename"),
                icon: <Pencil aria-hidden />,
                onSelect: () => setRenaming(true),
              },
              conv.data.pinned
                ? {
                    label: t("chat.unpin"),
                    icon: <PinOff aria-hidden />,
                    onSelect: () => update.mutate({ id, pinned: false }),
                  }
                : {
                    label: t("chat.pin"),
                    icon: <Pin aria-hidden />,
                    onSelect: () => update.mutate({ id, pinned: true }),
                  },
              {
                label: t("chat.archive"),
                icon: <Archive aria-hidden />,
                onSelect: () =>
                  archive.mutate(id, {
                    onSuccess: () => {
                      toast({ title: t("chat.archived"), detail: title });
                      void navigate({ to: "/" });
                    },
                  }),
              },
            ]}
          />
        ) : null}
      </header>

      <div className="mx-auto w-full max-w-[780px] flex-1 px-4 pt-4 pb-10 sm:px-6">
        {conv.isPending ? (
          <Loading className="gap-4">
            <Skeleton className="ms-auto h-10 w-2/3" />
            <Skeleton className="h-24 w-full" />
          </Loading>
        ) : (
          <ol className="flex flex-col gap-8">
            {messages.map((m) =>
              m.role === "user" ? (
                <UserMessage key={m.id} message={m} />
              ) : (
                <AssistantMessage key={m.id} message={m} conversationId={id} />
              ),
            )}
            {streaming ? <StreamingMessage text={reply.text} /> : null}
            {!streaming && lastIsQuestion ? (
              <ReplyError
                code={reply.error ?? "network"}
                onRetry={
                  reply.error === "refused" || reply.error === "spending_cap_reached"
                    ? undefined
                    : () => void startReply(id, queryClient)
                }
              />
            ) : null}
            {!streaming && !lastIsQuestion && reply.error ? (
              <ReplyError code={reply.error} />
            ) : null}
          </ol>
        )}
      </div>

      <div className="sticky bottom-0 z-10 bg-linear-to-t from-background from-70% to-transparent pt-6 pb-3">
        <div className="mx-auto flex max-w-[780px] flex-col gap-2 px-4 sm:px-6">
          <SpendingNotice />
          {sendError ? <FormError error={sendError} /> : null}
          <Composer
            onSubmit={submit}
            onStop={() => stopReply(id)}
            busy={streaming}
            sending={send.isPending}
            placeholder={t("composer.placeholderFollowUp")}
            autoFocus
          />
          <p className="text-center text-[11px] text-fg-muted">{t("composer.disclaimer")}</p>
        </div>
      </div>
    </div>
  );
}
