import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import {
  Archive,
  BookOpen,
  Bot,
  Building2,
  ChartColumn,
  FolderKanban,
  Moon,
  MoreHorizontal,
  PanelLeftClose,
  Pencil,
  Pin,
  PinOff,
  Search,
  Settings,
  SquarePen,
  Sun,
  Users,
  X,
} from "lucide-react";
import { type FormEvent, useEffect, useState } from "react";
import {
  type ConversationSummary,
  useArchiveConversation,
  useConversations,
  useUpdateConversation,
} from "../../api/chat";
import { useMe } from "../../api/queries";
import { type MessageKey, useI18n } from "../../i18n";
import { type GroupKey, groupChats } from "../../lib/chat-groups";
import { cn } from "../../lib/cn";
import { withViewTransition } from "../../lib/motion";
import { useTheme } from "../../theme";
import { useToast } from "../toast";
import { Menu } from "../ui/menu";

const workspace = [
  { to: "/projects", label: "nav.projects", icon: FolderKanban },
  { to: "/clients", label: "nav.clients", icon: Building2 },
  { to: "/library", label: "nav.library", icon: BookOpen },
  { to: "/assistants", label: "nav.assistants", icon: Bot },
  { to: "/usage", label: "nav.usage", icon: ChartColumn },
  { to: "/team", label: "nav.team", icon: Users },
  { to: "/organisation", label: "nav.organisation", icon: Settings },
] as const satisfies readonly { to: string; label: MessageKey; icon: unknown }[];

const row =
  "group/row relative flex h-8 items-center gap-2.5 rounded-md px-2 text-[14px] text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus data-[status=active]:bg-hover data-[status=active]:text-fg [&>svg]:size-4 [&>svg]:shrink-0";

export const searchInputId = "chat-search";

function useDebounced(value: string, ms: number) {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), ms);
    return () => clearTimeout(timer);
  }, [value, ms]);
  return debounced;
}

export function Sidebar({
  onCollapse,
  onClose,
}: {
  onCollapse?: () => void;
  onClose?: () => void;
}) {
  const { t, locale, setLocale } = useI18n();
  const me = useMe();
  const { theme, toggle } = useTheme();
  const [query, setQuery] = useState("");
  const search = useDebounced(query.trim(), 250);
  const chats = useConversations(search);
  const groups = groupChats(chats.data ?? []);
  const initials = (me.data?.display_name ?? "")
    .split(/\s+/)
    .map((p) => p.charAt(0))
    .join("")
    .slice(0, 2)
    .toUpperCase();

  const groupLabel = (key: GroupKey) => {
    if (!key.startsWith("older:"))
      return t(`chat.group.${key as Exclude<GroupKey, `older:${string}`>}` as const);
    const [y, mo] = key.slice(6).split("-").map(Number);
    return new Intl.DateTimeFormat(locale === "ar" ? "ar-SA-u-ca-gregory-nu-latn" : "en-GB", {
      month: "long",
      year: "numeric",
      timeZone: "UTC",
    }).format(new Date(Date.UTC(y ?? 2026, (mo ?? 1) - 1, 1)));
  };

  return (
    <aside
      aria-label={t("nav.main")}
      className="flex h-full w-[272px] flex-col bg-surface ltr:shadow-[inset_-1px_0_0_var(--line)] rtl:shadow-[inset_1px_0_0_var(--line)]"
    >
      <div className="flex h-14 shrink-0 items-center gap-2 px-3">
        <Link
          to="/"
          className="flex items-center gap-2.5 rounded-md px-1 outline-none focus-visible:shadow-focus"
        >
          <span
            aria-hidden
            className="flex size-6 items-center justify-center rounded-md bg-fg font-mono text-[11px] font-semibold text-background"
          >
            SO
          </span>
          <span className="text-[15px] font-semibold ltr:tracking-[-0.02em]">{t("app.name")}</span>
        </Link>
        <span className="flex-1" />
        {onCollapse ? (
          <button
            type="button"
            onClick={onCollapse}
            aria-label={t("nav.collapse")}
            title={t("nav.collapse")}
            className="flex size-8 items-center justify-center rounded-md text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
          >
            <PanelLeftClose aria-hidden className="size-4 rtl:-scale-x-100" />
          </button>
        ) : null}
        {onClose ? (
          <button
            type="button"
            onClick={onClose}
            aria-label={t("nav.closeMenu")}
            className="flex size-8 items-center justify-center rounded-md text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
          >
            <X aria-hidden className="size-4" />
          </button>
        ) : null}
      </div>

      <div className="flex flex-col gap-1 px-2">
        <Link to="/" activeOptions={{ exact: true }} className={cn(row, "font-medium text-fg")}>
          <SquarePen aria-hidden />
          {t("nav.newChat")}
          <kbd className="ms-auto hidden font-sans text-[11px] text-fg-muted group-hover/row:inline">
            ⇧⌘O
          </kbd>
        </Link>
        <div className="relative">
          <Search
            aria-hidden
            className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-fg-muted"
          />
          <label htmlFor={searchInputId} className="sr-only">
            {t("nav.search")}
          </label>
          <input
            id={searchInputId}
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("nav.search")}
            dir="auto"
            className="h-8 w-full rounded-md bg-background ps-8 pe-2 text-[13px] text-fg shadow-[inset_0_0_0_1px_var(--line-soft)] outline-none placeholder:text-fg-muted focus-visible:shadow-focus"
          />
        </div>
      </div>

      <nav aria-label={t("nav.workspace")} className="mt-3 flex flex-col gap-0.5 px-2">
        {workspace.map((item) => (
          <Link key={item.to} to={item.to} className={row}>
            <item.icon aria-hidden />
            {t(item.label)}
          </Link>
        ))}
      </nav>

      <div className="mt-4 min-h-0 flex-1 overflow-y-auto px-2 pb-3">
        <h2 className="sr-only">{t("nav.chats")}</h2>
        {chats.isPending ? null : groups.length === 0 ? (
          <p className="px-2 py-3 text-[13px] text-fg-muted">
            {search ? t("chat.noResults", { q: search }) : t("chat.empty")}
          </p>
        ) : (
          groups.map((group) => (
            <section key={group.key} className="mb-3">
              <h3 className="px-2 pt-2 pb-1 text-[12px] text-fg-muted">{groupLabel(group.key)}</h3>
              <ul className="flex flex-col gap-px">
                {group.items.map((chat) => (
                  <ChatRow key={chat.id} chat={chat} />
                ))}
              </ul>
            </section>
          ))
        )}
      </div>

      <div className="flex shrink-0 items-center gap-2 px-3 py-3 shadow-[0_-1px_0_var(--line-soft)]">
        <span
          aria-hidden
          className="flex size-8 shrink-0 items-center justify-center rounded-full bg-recessed text-[11px] font-medium text-fg-secondary shadow-[inset_0_0_0_1px_var(--line)]"
        >
          {initials}
        </span>
        <span className="flex min-w-0 flex-1 flex-col leading-4">
          <span className="truncate text-[13px]">{me.data?.display_name}</span>
          <span className="text-[12px] text-fg-muted">
            {me.data ? t(`role.${me.data.role}` as const) : ""}
          </span>
        </span>
        <button
          type="button"
          aria-label={t(theme === "dark" ? "theme.toLight" : "theme.toDark")}
          title={t(theme === "dark" ? "theme.toLight" : "theme.toDark")}
          onClick={(event) => {
            const box = event.currentTarget.getBoundingClientRect();
            toggle({ x: box.left + box.width / 2, y: box.top + box.height / 2 });
          }}
          className="flex size-8 items-center justify-center rounded-md text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
        >
          {theme === "dark" ? (
            <Moon aria-hidden className="size-4" />
          ) : (
            <Sun aria-hidden className="size-4" />
          )}
        </button>
        <button
          type="button"
          lang={locale === "ar" ? "en" : "ar"}
          aria-label={t("locale.switchLabel")}
          onClick={() => withViewTransition(() => setLocale(locale === "ar" ? "en" : "ar"))}
          className="h-8 rounded-md px-2 text-[13px] text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
        >
          {t("locale.switch")}
        </button>
      </div>
    </aside>
  );
}

function ChatRow({ chat }: { chat: ConversationSummary }) {
  const { t } = useI18n();
  const toast = useToast();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const update = useUpdateConversation();
  const archive = useArchiveConversation();
  const [editing, setEditing] = useState(false);
  const title = chat.title ?? t("chat.untitled");

  const rename = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const next = String(new FormData(e.currentTarget).get("title") ?? "").trim();
    setEditing(false);
    if (next && next !== chat.title) update.mutate({ id: chat.id, title: next });
  };

  if (editing) {
    return (
      <li>
        <form onSubmit={rename}>
          <label htmlFor={`rename-${chat.id}`} className="sr-only">
            {t("chat.renameLabel")}
          </label>
          <input
            id={`rename-${chat.id}`}
            name="title"
            defaultValue={chat.title ?? ""}
            maxLength={200}
            dir="auto"
            // biome-ignore lint/a11y/noAutofocus: renaming starts from the menu, so focus moves into the field
            autoFocus
            onBlur={(e) => e.currentTarget.form?.requestSubmit()}
            onKeyDown={(e) => {
              if (e.key === "Escape") setEditing(false);
            }}
            className="h-8 w-full rounded-md bg-background px-2 text-[14px] shadow-focus outline-none"
          />
        </form>
      </li>
    );
  }

  return (
    <li className="group/chat relative">
      <Link to="/chat/$id" params={{ id: chat.id }} className={cn(row, "pe-9")} title={title}>
        <span className="me-auto min-w-0 truncate" dir="auto">
          {title}
        </span>
        {chat.project_code ? (
          <bdi dir="ltr" className="shrink-0 font-mono text-[10px] text-fg-muted">
            {chat.project_code.slice(4)}
          </bdi>
        ) : null}
      </Link>
      <Menu
        label={t("chat.menu")}
        trigger={<MoreHorizontal aria-hidden className="size-4" />}
        className="absolute end-1 top-1/2 -translate-y-1/2 opacity-0 group-focus-within/chat:opacity-100 group-hover/chat:opacity-100"
        items={[
          {
            label: t("chat.rename"),
            icon: <Pencil aria-hidden />,
            onSelect: () => setEditing(true),
          },
          chat.pinned
            ? {
                label: t("chat.unpin"),
                icon: <PinOff aria-hidden />,
                onSelect: () => update.mutate({ id: chat.id, pinned: false }),
              }
            : {
                label: t("chat.pin"),
                icon: <Pin aria-hidden />,
                onSelect: () => update.mutate({ id: chat.id, pinned: true }),
              },
          {
            label: t("chat.archive"),
            icon: <Archive aria-hidden />,
            onSelect: () =>
              archive.mutate(chat.id, {
                onSuccess: () => {
                  toast({ title: t("chat.archived"), detail: title });
                  if (pathname === `/chat/${chat.id}`) void navigate({ to: "/" });
                },
              }),
          },
        ]}
      />
    </li>
  );
}
