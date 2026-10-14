import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import {
  ArrowUpRight,
  BookOpen,
  Bot,
  ClipboardCheck,
  FileSearch,
  GitBranch,
  Mail,
  MessageSquare,
} from "lucide-react";
import * as m from "motion/react-m";
import { useEffect, useState } from "react";
import { useAssistants } from "../api/assistants";
import { useConversations, useSendMessage } from "../api/chat";
import { useDocuments, useMe, useProjects } from "../api/queries";
import { Composer, type ComposerSubmit } from "../components/chat/composer";
import { startReply } from "../components/chat/reply-store";
import { SpendingNotice } from "../components/chat/spending-notice";
import { FormError } from "../components/states";
import { Code } from "../components/ui/status";
import { type MessageKey, useI18n } from "../i18n";
import { ease, stagger } from "../lib/motion";
import { localDescription, localName } from "../lib/names";

const projectCode = /^[A-Z][A-Z0-9]{1,9}-\d{4}-\d{3,}$/;
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type HomeSearch = { project?: string; assistant?: string; starter?: number };

export const Route = createFileRoute("/")({
  validateSearch: (search: Record<string, unknown>): HomeSearch => ({
    ...(typeof search.project === "string" && projectCode.test(search.project)
      ? { project: search.project }
      : {}),
    ...(typeof search.assistant === "string" && uuid.test(search.assistant)
      ? { assistant: search.assistant }
      : {}),
    ...(typeof search.starter === "number" && Number.isInteger(search.starter)
      ? { starter: search.starter }
      : {}),
  }),
  component: Home,
});

const suggestions = [
  { key: "brief", icon: ClipboardCheck },
  { key: "gates", icon: GitBranch },
  { key: "followup", icon: Mail },
  { key: "file", icon: FileSearch },
] as const;

function greetingKey(): MessageKey {
  const hour = (new Date().getUTCHours() + 3) % 24;
  if (hour >= 5 && hour < 12) return "home.morning";
  if (hour >= 12 && hour < 17) return "home.afternoon";
  return "home.evening";
}

function Home() {
  const { t, locale, formatDateTime } = useI18n();
  const search = Route.useSearch();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const me = useMe();
  const projects = useProjects({});
  const chats = useConversations();
  const library = useDocuments({ library: true });
  const assistants = useAssistants();
  const send = useSendMessage();
  const [project, setProject] = useState(search.project ?? "");
  const [prefill, setPrefill] = useState<{ text: string; at: number }>();
  const assistant = assistants.data?.find((a) => a.id === search.assistant);

  const chooseAssistant = (id: string) =>
    navigate({
      to: "/",
      search: ({ project: p }) => ({
        ...(p ? { project: p } : {}),
        ...(id ? { assistant: id } : {}),
      }),
      replace: true,
    });

  // A starter picked on the assistant's page arrives as its index; fill it in once, then drop it from the URL.
  useEffect(() => {
    if (search.starter === undefined || !assistant) return;
    const text = assistant.starters[search.starter];
    if (text) setPrefill({ text, at: Date.now() });
    void navigate({
      to: "/",
      search: ({ project: p }) => ({ ...(p ? { project: p } : {}), assistant: assistant.id }),
      replace: true,
    });
  }, [search.starter, assistant, navigate]);
  const firstName = me.data?.display_name.split(/\s+/)[0] ?? "";
  const canEditLibrary = me.data?.role === "admin" || me.data?.role === "lead";

  const submit = async ({ content, attachmentIds }: ComposerSubmit) => {
    try {
      const { conversation } = await send.mutateAsync({
        content,
        ...(attachmentIds.length > 0 ? { attachment_ids: attachmentIds } : {}),
        ...(project ? { project_code: project } : {}),
        ...(assistant ? { assistant_id: assistant.id } : {}),
      });
      void startReply(conversation.id, queryClient);
      void navigate({ to: "/chat/$id", params: { id: conversation.id } });
      return true;
    } catch {
      return false;
    }
  };

  const projectPicker = (
    <label className="flex min-w-0 items-center gap-1.5 text-[12px] text-fg-secondary">
      <span className="sr-only">{t("composer.project")}</span>
      <select
        value={project}
        onChange={(e) => setProject(e.target.value)}
        // A chosen project shows its code first, which reads left to right even in Arabic.
        dir={project ? "ltr" : undefined}
        className="h-8 max-w-72 min-w-0 cursor-pointer truncate rounded-lg bg-transparent px-2 text-[13px] text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
      >
        <option value="">{t("composer.noProject")}</option>
        {(projects.data ?? []).map((p) => (
          <option key={p.id} value={p.code}>
            {p.code} · {p.title}
          </option>
        ))}
      </select>
    </label>
  );

  const assistantPicker =
    (assistants.data ?? []).length > 0 ? (
      <label className="flex min-w-0 items-center gap-1.5 text-[12px] text-fg-secondary">
        <span className="sr-only">{t("composer.assistant")}</span>
        <select
          value={assistant?.id ?? ""}
          onChange={(e) => void chooseAssistant(e.target.value)}
          className="h-8 max-w-48 min-w-0 cursor-pointer truncate rounded-lg bg-transparent px-2 text-[13px] text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
        >
          <option value="">{t("composer.noAssistant")}</option>
          {(assistants.data ?? []).map((a) => (
            <option key={a.id} value={a.id}>
              {localName(a, locale)}
            </option>
          ))}
        </select>
      </label>
    ) : null;

  const recent = (chats.data ?? []).slice(0, 3);
  return (
    <div className="flex min-h-full flex-col items-center justify-center px-4 py-12 sm:px-6">
      <div className="flex w-full max-w-[720px] flex-col gap-6">
        <m.div
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4, ease }}
          className="flex flex-col items-center gap-3 text-center"
        >
          <span
            aria-hidden
            className="flex size-10 items-center justify-center rounded-xl bg-fg font-mono text-[14px] font-semibold text-background shadow-[0_0_24px_var(--glow)]"
          >
            SO
          </span>
          <h1 className="text-[28px] leading-9 font-semibold text-balance sm:text-[32px] sm:leading-10 ltr:tracking-[-0.03em]">
            {me.data ? t(greetingKey(), { name: firstName }) : " "}
          </h1>
          {assistant ? (
            <div className="flex max-w-[56ch] flex-col items-center gap-1.5">
              <Link
                to="/assistants/$id"
                params={{ id: assistant.id }}
                className="flex items-center gap-1.5 rounded-full bg-recessed px-3 py-1 text-[13px] font-medium outline-none hover:text-fg focus-visible:shadow-focus"
                dir="auto"
              >
                <Bot aria-hidden className="size-3.5 text-fg-muted" />
                {localName(assistant, locale)}
              </Link>
              {localDescription(assistant, locale) ? (
                <p className="text-[14px] text-fg-secondary text-balance" dir="auto">
                  {localDescription(assistant, locale)}
                </p>
              ) : null}
            </div>
          ) : (
            <p className="max-w-[52ch] text-[14px] text-fg-secondary text-balance">
              {t("home.subtitle")}
            </p>
          )}
        </m.div>

        <SpendingNotice />
        {send.isError ? <FormError error={send.error} /> : null}
        <Composer
          onSubmit={submit}
          sending={send.isPending}
          placeholder={
            assistant
              ? t("composer.placeholderAssistant", { name: localName(assistant, locale) })
              : t("composer.placeholder")
          }
          autoFocus
          prefill={prefill}
          footer={
            <>
              {assistantPicker}
              {projectPicker}
            </>
          }
        />

        {library.data && library.data.length === 0 && canEditLibrary ? (
          <p className="flex flex-wrap items-center justify-center gap-x-2 gap-y-1 text-center text-[13px] text-fg-secondary">
            <BookOpen aria-hidden className="size-4 text-fg-muted" />
            {t("home.libraryEmpty")}
            <Link to="/library" className="text-accent underline-offset-2 hover:underline">
              {t("home.libraryEmptyAction")}
            </Link>
          </p>
        ) : null}

        {assistant ? (
          <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {assistant.starters.map((text, i) => (
              <m.li
                key={text}
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.3, ease, delay: stagger(i, 0.05) }}
              >
                <button
                  type="button"
                  onClick={() => setPrefill({ text, at: Date.now() })}
                  className="flex h-full w-full items-start gap-3 rounded-xl bg-surface px-4 py-3 text-start shadow-border outline-none hover:bg-hover focus-visible:shadow-focus"
                >
                  <MessageSquare aria-hidden className="mt-0.5 size-4 shrink-0 text-fg-muted" />
                  <span className="line-clamp-3 text-[13px] text-fg-secondary" dir="auto">
                    {text}
                  </span>
                </button>
              </m.li>
            ))}
          </ul>
        ) : (
          <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {suggestions.map((s, i) => (
              <m.li
                key={s.key}
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.3, ease, delay: 0.1 + stagger(i, 0.05) }}
              >
                <button
                  type="button"
                  onClick={() =>
                    setPrefill({
                      text: t(`home.suggestion.${s.key}.prompt` as const),
                      at: Date.now(),
                    })
                  }
                  className="flex h-full w-full items-start gap-3 rounded-xl bg-surface px-4 py-3 text-start shadow-border outline-none hover:bg-hover focus-visible:shadow-focus"
                >
                  <s.icon aria-hidden className="mt-0.5 size-4 shrink-0 text-fg-muted" />
                  <span className="flex flex-col gap-0.5">
                    <span className="text-[14px] font-medium">
                      {t(`home.suggestion.${s.key}.title` as const)}
                    </span>
                    <span className="line-clamp-2 text-[13px] text-fg-secondary">
                      {t(`home.suggestion.${s.key}.prompt` as const)}
                    </span>
                  </span>
                </button>
              </m.li>
            ))}
          </ul>
        )}

        {recent.length > 0 ? (
          <section className="flex flex-col gap-2">
            <h2 className="text-[12px] text-fg-muted">{t("home.jumpBack")}</h2>
            <ul className="flex flex-col">
              {recent.map((c) => (
                <li key={c.id} className="shadow-divider last:shadow-none">
                  <Link
                    to="/chat/$id"
                    params={{ id: c.id }}
                    className="group flex items-center gap-3 rounded-md px-2 py-2.5 outline-none hover:bg-hover focus-visible:shadow-focus"
                  >
                    <span className="flex min-w-0 flex-1 flex-col items-start">
                      <span className="max-w-full truncate text-[14px]" dir="auto">
                        {c.title ?? t("chat.untitled")}
                      </span>
                      <span className="text-[12px] text-fg-muted">
                        {c.project_code ? (
                          <Code className="text-[11px] font-normal">{c.project_code}</Code>
                        ) : null}
                        {c.project_code ? " · " : ""}
                        {c.assistant_name ? <bdi>{c.assistant_name} · </bdi> : null}
                        {formatDateTime(c.last_message_at)}
                      </span>
                    </span>
                    <ArrowUpRight
                      aria-hidden
                      className="size-4 text-fg-muted opacity-0 group-hover:opacity-100 rtl:-scale-x-100"
                    />
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ) : null}
      </div>
    </div>
  );
}
