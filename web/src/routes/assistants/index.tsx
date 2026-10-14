import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { Bot, MessageSquarePlus, Plus } from "lucide-react";
import * as m from "motion/react-m";
import { type AssistantSummary, useAssistants } from "../../api/assistants";
import { useDepartments, useMe } from "../../api/queries";
import { EmptyState, ErrorState } from "../../components/states";
import { buttonVariants } from "../../components/ui/button";
import { Card, Loading, PageHeader, Skeleton } from "../../components/ui/layout";
import { Badge } from "../../components/ui/status";
import { useI18n } from "../../i18n";
import { cn } from "../../lib/cn";
import { ease, stagger } from "../../lib/motion";
import { localDescription, localName } from "../../lib/names";

export const Route = createFileRoute("/assistants/")({
  validateSearch: (search: Record<string, unknown>): { archived?: true } =>
    search.archived === true ? { archived: true } : {},
  component: AssistantsPage,
});

function AssistantsPage() {
  const { t } = useI18n();
  const search = Route.useSearch();
  const navigate = useNavigate({ from: "/assistants/" });
  const me = useMe();
  const canManage = me.data?.role === "admin" || me.data?.role === "lead";
  const showArchived = canManage && search.archived === true;
  const assistants = useAssistants(showArchived);
  const items = assistants.data ?? [];

  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        title={t("assistants.title")}
        description={t("assistants.subtitle")}
        actions={
          canManage ? (
            <Link to="/assistants/new" className={buttonVariants({ variant: "primary" })}>
              <Plus aria-hidden />
              {t("assistants.new")}
            </Link>
          ) : undefined
        }
      />

      {canManage ? (
        <label className="flex w-fit cursor-pointer items-center gap-2 text-[13px] text-fg-secondary">
          <input
            type="checkbox"
            checked={showArchived}
            onChange={(e) =>
              navigate({ search: e.target.checked ? { archived: true } : {}, replace: true })
            }
            className="size-4 accent-fg"
          />
          {t("assistants.showArchived")}
        </label>
      ) : null}

      {assistants.isError ? (
        <ErrorState error={assistants.error} onRetry={() => void assistants.refetch()} />
      ) : assistants.isPending ? (
        <Loading className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-44 rounded-xl" />
          ))}
        </Loading>
      ) : items.length === 0 ? (
        <Card>
          <EmptyState
            visual={<Bot aria-hidden className="size-8 text-fg-muted" />}
            title={t("assistants.empty")}
            body={canManage ? t("assistants.emptyManager") : t("assistants.emptyMember")}
            action={
              canManage ? (
                <Link
                  to="/assistants/new"
                  className={buttonVariants({ variant: "primary", size: "sm" })}
                >
                  {t("assistants.new")}
                </Link>
              ) : undefined
            }
          />
        </Card>
      ) : (
        <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {items.map((a, i) => (
            <m.li
              key={a.id}
              initial={{ opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.28, ease, delay: stagger(i) }}
            >
              <AssistantCard assistant={a} />
            </m.li>
          ))}
        </ul>
      )}

      <p className="text-[12px] text-fg-muted">{t("assistants.drafts")}</p>
    </div>
  );
}

function AssistantCard({ assistant: a }: { assistant: AssistantSummary }) {
  const { t, locale, formatList } = useI18n();
  const departments = useDepartments();
  const names = new Map((departments.data ?? []).map((d) => [d.id, localName(d, locale)]));
  const audience =
    a.department_ids.length === 0
      ? t("assistants.everyone")
      : formatList(a.department_ids.flatMap((id) => names.get(id) ?? []));
  const description = localDescription(a, locale);

  return (
    <Card className="relative flex h-full flex-col gap-3 p-5 hover:bg-hover has-[a:focus-visible]:shadow-focus">
      <div className="flex items-start gap-3">
        <span
          aria-hidden
          className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-recessed text-fg-secondary"
        >
          <Bot className="size-4" />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <Link
            to="/assistants/$id"
            params={{ id: a.id }}
            className="truncate text-[15px] font-medium outline-none after:absolute after:inset-0 after:rounded-xl"
            dir="auto"
          >
            {localName(a, locale)}
          </Link>
          <span className="truncate text-[12px] text-fg-muted">{audience}</span>
        </div>
        {a.archived_at ? <Badge>{t("assistants.archived")}</Badge> : null}
      </div>
      {description ? (
        <p className="line-clamp-3 text-[13px] text-fg-secondary" dir="auto">
          {description}
        </p>
      ) : null}
      <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-2 pt-1 text-[12px] text-fg-muted">
        <span>{t(`assistants.knowledge.${a.knowledge}` as const)}</span>
        <span aria-hidden>·</span>
        <span>{t(`assistants.effort.${a.effort}` as const)}</span>
        {a.archived_at ? null : (
          <Link
            to="/"
            search={{ assistant: a.id }}
            className={cn(buttonVariants({ size: "sm" }), "relative z-10 ms-auto")}
          >
            <MessageSquarePlus aria-hidden />
            {t("assistants.start")}
          </Link>
        )}
      </div>
    </Card>
  );
}
