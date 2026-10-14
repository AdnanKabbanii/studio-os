import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowUpRight, MessageSquarePlus, Pencil } from "lucide-react";
import { type ReactNode, useState } from "react";
import {
  type Assistant,
  useArchiveAssistant,
  useAssistant,
  useAssistantVersions,
} from "../../api/assistants";
import { errorCode } from "../../api/client";
import { useDepartments, useMe } from "../../api/queries";
import { EmptyState, ErrorState, FormError } from "../../components/states";
import { useToast } from "../../components/toast";
import { Button, buttonVariants } from "../../components/ui/button";
import { Card, Loading, PageHeader, SectionTitle, Skeleton } from "../../components/ui/layout";
import { Badge, Code } from "../../components/ui/status";
import { useI18n } from "../../i18n";
import { localDescription, localName } from "../../lib/names";

export const Route = createFileRoute("/assistants/$id")({
  component: AssistantPage,
});

function AssistantPage() {
  const { id } = Route.useParams();
  const { t, locale } = useI18n();
  const me = useMe();
  const canManage = me.data?.role === "admin" || me.data?.role === "lead";
  const assistant = useAssistant(id);

  if (assistant.isError) {
    return errorCode(assistant.error) === "not_found" ? (
      <Card>
        <EmptyState
          title={t("assistants.notFound")}
          action={
            <Link to="/assistants" className={buttonVariants({ size: "sm" })}>
              {t("assistants.back")}
            </Link>
          }
        />
      </Card>
    ) : (
      <ErrorState error={assistant.error} onRetry={() => void assistant.refetch()} />
    );
  }
  if (!assistant.data) {
    return (
      <Loading className="gap-6">
        <Skeleton className="h-10 w-72" />
        <Skeleton className="h-48 w-full rounded-xl" />
      </Loading>
    );
  }

  const a = assistant.data;
  const archived = a.archived_at !== undefined;
  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        eyebrow={
          <Link to="/assistants" className="text-[13px] hover:text-fg">
            {t("assistants.back")}
          </Link>
        }
        title={
          <span className="flex flex-wrap items-center gap-3" dir="auto">
            {localName(a, locale)}
            {archived ? <Badge>{t("assistants.archived")}</Badge> : null}
          </span>
        }
        description={
          localDescription(a, locale) ? (
            <span dir="auto">{localDescription(a, locale)}</span>
          ) : undefined
        }
        actions={
          archived ? undefined : (
            <>
              {canManage ? (
                <Link to="/assistants/$id/edit" params={{ id }} className={buttonVariants()}>
                  <Pencil aria-hidden />
                  {t("assistants.edit")}
                </Link>
              ) : null}
              <Link
                to="/"
                search={{ assistant: id }}
                className={buttonVariants({ variant: "primary" })}
              >
                <MessageSquarePlus aria-hidden />
                {t("assistants.start")}
              </Link>
            </>
          )
        }
      />

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
        <div className="flex min-w-0 flex-col gap-6">
          {a.starters.length > 0 ? (
            <Card className="flex flex-col gap-3 p-5">
              <SectionTitle>{t("assistants.starters")}</SectionTitle>
              <ul className="flex flex-col">
                {a.starters.map((s, i) => (
                  <li key={s} className="shadow-divider last:shadow-none">
                    {archived ? (
                      <p className="py-2.5 text-[14px] text-fg-secondary" dir="auto">
                        {s}
                      </p>
                    ) : (
                      <Link
                        to="/"
                        search={{ assistant: id, starter: i }}
                        className="group flex items-center gap-3 rounded-md px-2 py-2.5 text-[14px] outline-none hover:bg-hover focus-visible:shadow-focus"
                      >
                        <span className="min-w-0 flex-1" dir="auto">
                          {s}
                        </span>
                        <ArrowUpRight
                          aria-hidden
                          className="size-4 shrink-0 text-fg-muted opacity-0 group-hover:opacity-100 rtl:-scale-x-100"
                        />
                      </Link>
                    )}
                  </li>
                ))}
              </ul>
            </Card>
          ) : null}

          {a.instructions !== undefined ? (
            <Card className="flex flex-col gap-3 p-5">
              <SectionTitle>{t("assistants.instructions")}</SectionTitle>
              <p className="text-[12px] text-fg-muted">{t("assistants.instructionsPrivate")}</p>
              <div
                className="max-h-[480px] overflow-y-auto rounded-lg bg-recessed p-4 text-[13px] leading-6 whitespace-pre-wrap"
                dir="auto"
              >
                {a.instructions}
              </div>
            </Card>
          ) : null}

          {canManage ? <Versions id={id} /> : null}
        </div>

        <div className="flex flex-col gap-6">
          <Details assistant={a} />
          {canManage && !archived ? <ArchiveCard assistant={a} /> : null}
          <p className="text-[12px] text-fg-muted">{t("assistants.drafts")}</p>
        </div>
      </div>
    </div>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1 py-3 shadow-divider last:shadow-none">
      <dt className="text-[12px] text-fg-muted">{label}</dt>
      <dd className="text-[14px]">{children}</dd>
    </div>
  );
}

function Details({ assistant: a }: { assistant: Assistant }) {
  const { t, locale, formatDateTime, formatList } = useI18n();
  const departments = useDepartments();
  const names = new Map((departments.data ?? []).map((d) => [d.id, localName(d, locale)]));
  return (
    <Card className="px-5 py-2">
      <dl className="flex flex-col">
        <Row label={t("assistants.form.knowledge")}>
          {t(`assistants.knowledge.${a.knowledge}` as const)}
          {a.knowledge === "selected" ? (
            <ul className="mt-2 flex flex-col gap-1">
              {a.documents.map((d) => (
                <li key={d.id} className="flex items-center gap-2 text-[13px] text-fg-secondary">
                  <span className="min-w-0 truncate" dir="auto">
                    {d.title}
                  </span>
                  {d.archived ? <Badge>{t("assistants.archived")}</Badge> : null}
                </li>
              ))}
            </ul>
          ) : null}
        </Row>
        <Row label={t("assistants.form.effort")}>{t(`assistants.effort.${a.effort}` as const)}</Row>
        <Row label={t("assistants.form.access")}>
          {a.department_ids.length === 0
            ? t("assistants.everyone")
            : formatList(a.department_ids.flatMap((id) => names.get(id) ?? []))}
        </Row>
        <Row label={t("assistants.currentVersion")}>
          {t("assistants.version", { n: a.version })}
          <span className="block text-[13px] text-fg-secondary">
            {a.version_by_name} · {formatDateTime(a.version_at)}
          </span>
        </Row>
        <Row label={t("assistants.form.key")}>
          <Code className="text-[12px]">{a.key}</Code>
        </Row>
        <Row label={t("assistants.createdBy")}>
          <span className="text-[13px] text-fg-secondary">
            {a.created_by_name} · {formatDateTime(a.created_at)}
          </span>
        </Row>
      </dl>
    </Card>
  );
}

function Versions({ id }: { id: string }) {
  const { t, formatDateTime } = useI18n();
  const versions = useAssistantVersions(id, true);
  return (
    <Card className="flex flex-col gap-3 p-5">
      <SectionTitle>{t("assistants.history")}</SectionTitle>
      {versions.isError ? (
        <FormError error={versions.error} />
      ) : !versions.data ? (
        <Loading className="gap-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </Loading>
      ) : (
        <ol className="flex flex-col">
          {versions.data.map((v) => (
            <li
              key={v.version}
              className="flex flex-col gap-1 py-3 shadow-divider last:shadow-none"
            >
              <span className="flex flex-wrap items-center gap-x-2 text-[14px]">
                <span className="font-medium">{t("assistants.version", { n: v.version })}</span>
                <span className="text-[13px] text-fg-muted">
                  {v.created_by_name} · {formatDateTime(v.created_at)}
                </span>
              </span>
              <span className="text-[12px] text-fg-muted">
                {t(`assistants.knowledge.${v.knowledge}` as const)} ·{" "}
                {t(`assistants.effort.${v.effort}` as const)}
              </span>
              {v.note ? (
                <span className="text-[13px] text-fg-secondary" dir="auto">
                  {v.note}
                </span>
              ) : null}
            </li>
          ))}
        </ol>
      )}
    </Card>
  );
}

function ArchiveCard({ assistant: a }: { assistant: Assistant }) {
  const { t } = useI18n();
  const toast = useToast();
  const archive = useArchiveAssistant();
  const [confirming, setConfirming] = useState(false);
  return (
    <Card className="flex flex-col items-start gap-3 p-5">
      <p className="text-[13px] text-fg-secondary">{t("assistants.archiveConfirm")}</p>
      {archive.isError ? <FormError error={archive.error} /> : null}
      <div className="flex gap-2">
        <Button
          size="sm"
          pending={archive.isPending}
          disabled={archive.isPending}
          onClick={() => {
            if (!confirming) {
              setConfirming(true);
              return;
            }
            archive.mutate(a.id, {
              onSuccess: () => toast({ title: t("assistants.archivedToast"), detail: a.name }),
            });
          }}
        >
          {confirming ? t("assistants.confirmArchive") : t("assistants.archive")}
        </Button>
        {confirming ? (
          <Button size="sm" variant="ghost" onClick={() => setConfirming(false)}>
            {t("common.cancel")}
          </Button>
        ) : null}
      </div>
    </Card>
  );
}
