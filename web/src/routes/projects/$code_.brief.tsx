import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { ArrowLeft, FileText, RotateCcw } from "lucide-react";
import { useEffect, useState } from "react";
import {
  type BriefCheck,
  type BriefScore,
  finished,
  useBriefCheck,
  useBriefChecks,
} from "../../api/brief";
import { useProject } from "../../api/queries";
import { FieldRow } from "../../components/brief/field-row";
import { FollowUp } from "../../components/brief/follow-up";
import { ScoreCard, usePercent } from "../../components/brief/score";
import { StartCheckForm } from "../../components/brief/start-form";
import { ErrorState } from "../../components/states";
import { Button } from "../../components/ui/button";
import { Card, Loading, PageHeader, SectionTitle, Skeleton } from "../../components/ui/layout";
import { Code, StatusDot } from "../../components/ui/status";
import { useI18n } from "../../i18n";
import { cn } from "../../lib/cn";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export const Route = createFileRoute("/projects/$code_/brief")({
  validateSearch: (search: Record<string, unknown>): { check?: string } =>
    typeof search.check === "string" && uuid.test(search.check) ? { check: search.check } : {},
  component: BriefPage,
});

function BriefPage() {
  const { code } = Route.useParams();
  const search = Route.useSearch();
  const navigate = useNavigate();
  const { t } = useI18n();
  const project = useProject(code);
  const checks = useBriefChecks(code);
  const selected = search.check ?? checks.data?.[0]?.id;
  const check = useBriefCheck(selected);
  const [starting, setStarting] = useState(false);
  const busy = checks.data?.some((c) => !finished(c.status)) ?? false;

  const back = (
    <Link
      to="/projects/$code"
      params={{ code }}
      className="group inline-flex items-center gap-2 self-start rounded-md text-[14px] text-fg-secondary outline-none transition-colors duration-150 hover:text-fg focus-visible:shadow-focus"
    >
      <ArrowLeft aria-hidden className="size-4 rtl:rotate-180" />
      {t("brief.back")}
    </Link>
  );

  if (project.isError) {
    return (
      <div className="flex flex-col gap-6">
        {back}
        <ErrorState error={project.error} onRetry={() => project.refetch()} />
      </div>
    );
  }
  if (project.isPending || checks.isPending) {
    return (
      <Loading className="gap-6">
        {back}
        <Skeleton className="h-10 w-72" />
        <Skeleton className="h-48 w-full" />
      </Loading>
    );
  }

  const p = project.data;
  const showForm = starting || checks.data?.length === 0;
  return (
    <div className="flex flex-col gap-8">
      {back}
      <PageHeader
        eyebrow={<Code>{p.code}</Code>}
        title={t("brief.title")}
        description={<span dir="auto">{p.title}</span>}
        actions={
          showForm ? null : (
            <Button onClick={() => setStarting(true)} disabled={busy}>
              <RotateCcw aria-hidden />
              {t("brief.again")}
            </Button>
          )
        }
      />

      {showForm ? (
        <StartCheckForm
          code={p.code}
          onCancel={checks.data && checks.data.length > 0 ? () => setStarting(false) : undefined}
          onStarted={(c) => {
            setStarting(false);
            void navigate({
              to: "/projects/$code/brief",
              params: { code },
              search: { check: c.id },
            });
          }}
        />
      ) : check.isError ? (
        <ErrorState error={check.error} onRetry={() => check.refetch()} />
      ) : check.data ? (
        <CheckView check={check.data} onRetry={() => setStarting(true)} />
      ) : (
        <Loading className="gap-4">
          <Skeleton className="h-48 w-full" />
        </Loading>
      )}

      {checks.data && checks.data.length > 1 ? <History code={code} selected={selected} /> : null}
    </div>
  );
}

function CheckView({ check, onRetry }: { check: BriefCheck; onRetry: () => void }) {
  if (check.status === "queued" || check.status === "running") return <Running check={check} />;
  if (check.status === "failed" || !check.reviewed)
    return <Failed check={check} onRetry={onRetry} />;
  return <Completed check={{ ...check, reviewed: check.reviewed }} />;
}

function useLabel() {
  const { locale } = useI18n();
  return (text: { en: string; ar: string }) => (locale === "ar" ? text.ar : text.en);
}

function Running({ check }: { check: BriefCheck }) {
  const { t, formatNumber } = useI18n();
  const label = useLabel();
  const since = new Date(check.started_at ?? check.created_at).getTime();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  const seconds = Math.max(0, Math.round((now - since) / 1000));
  return (
    <Card className="p-6">
      <div role="status" className="flex flex-col gap-4">
        <div className="flex items-center gap-3">
          <StatusDot tone="blue" pulse />
          <span className="text-[16px] font-medium">{t("brief.running.title")}</span>
          <span className="text-[13px] text-fg-muted tabular-nums">
            {t(check.status === "queued" ? "brief.queued" : "brief.running")} ·{" "}
            {formatNumber(seconds)}s
          </span>
        </div>
        <p className="max-w-[64ch] text-[14px] text-fg-secondary">
          {t("brief.running.body", { template: label(check.template.name) })}
        </p>
        <Documents check={check} />
      </div>
    </Card>
  );
}

const busyCodes = new Set(["overloaded", "rate_limited", "api_error", "timeout", "connection"]);

function Failed({ check, onRetry }: { check: BriefCheck; onRetry: () => void }) {
  const { t } = useI18n();
  const code = check.error_code ?? "failed";
  const reason =
    code === "refused" || code === "truncated" || code === "invalid_output"
      ? t(`brief.failed.${code}` as const)
      : busyCodes.has(code)
        ? t("brief.failed.busy")
        : t("brief.failed.other", { code });
  return (
    <Card className="flex flex-col items-start gap-4 p-6">
      <div className="flex items-center gap-2">
        <StatusDot tone="red" />
        <span className="font-medium">{t("brief.failed.title")}</span>
      </div>
      <p className="text-fg-secondary">{reason}</p>
      <Button size="sm" onClick={onRetry}>
        {t("brief.again")}
      </Button>
    </Card>
  );
}

function Completed({ check }: { check: BriefCheck & { reviewed: BriefScore } }) {
  const label = useLabel();
  const name = label(check.template.name);
  return (
    <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_360px]">
      <aside className="flex flex-col gap-6 lg:order-2">
        <ScoreCard check={check} />
        <FollowUp check={check} />
      </aside>
      <div className="flex flex-col gap-6 lg:order-1">
        <Card className="overflow-hidden">
          <div className="flex items-center justify-between gap-3 px-4 pt-5 pb-2 sm:px-6">
            <SectionTitle>{name}</SectionTitle>
            <span className="text-[12px] text-fg-muted tabular-nums">
              {check.items.filter((i) => i.status === "present").length}/
              {check.items.filter((i) => i.status !== "not_applicable").length}
            </span>
          </div>
          <ul>
            {check.items.map((i) => (
              <FieldRow key={i.key} item={i} check={check} />
            ))}
          </ul>
        </Card>
        <Card className="flex flex-col gap-3 p-6">
          <Documents check={check} />
        </Card>
      </div>
    </div>
  );
}

function Documents({ check }: { check: BriefCheck }) {
  const { t } = useI18n();
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-[13px] text-fg-secondary">{t("brief.documents")}</h3>
      <ul className="flex flex-wrap gap-2">
        <li className="inline-flex h-7 items-center gap-1.5 rounded-full bg-recessed px-2.5 text-[12px] text-fg-secondary">
          <span className="font-mono text-[11px] text-fg-muted">1</span>
          {t("brief.projectRecord")}
        </li>
        {check.documents.map((d) => (
          <li key={d.number}>
            <a
              href={`/api/documents/${d.document_id}/versions/${d.version}/file?inline=true`}
              target="_blank"
              rel="noopener"
              className="inline-flex h-7 max-w-72 items-center gap-1.5 rounded-full bg-surface px-2.5 text-[12px] text-fg-secondary shadow-border outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus"
            >
              <span className="font-mono text-[11px] text-fg-muted tabular-nums">{d.number}</span>
              <FileText aria-hidden className="size-3 shrink-0" />
              <span className="truncate" dir="auto">
                {d.title}
              </span>
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}

function History({ code, selected }: { code: string; selected: string | undefined }) {
  const { t, formatDateTime } = useI18n();
  const percent = usePercent();
  const checks = useBriefChecks(code);
  return (
    <Card className="overflow-hidden">
      <div className="px-4 pt-5 pb-2 sm:px-6">
        <SectionTitle>{t("brief.history")}</SectionTitle>
      </div>
      <ul>
        {(checks.data ?? []).map((c) => (
          <li key={c.id} className="shadow-divider last:shadow-none">
            <Link
              to="/projects/$code/brief"
              params={{ code }}
              search={{ check: c.id }}
              aria-current={c.id === selected ? "page" : undefined}
              className={cn(
                "flex items-center gap-4 px-4 py-3 text-[14px] outline-none hover:bg-hover focus-visible:shadow-focus sm:px-6",
                c.id === selected && "bg-hover",
              )}
            >
              <span className="w-14 shrink-0 font-medium tabular-nums">
                {c.reviewed ? `${percent(c.reviewed.percent)}%` : "—"}
              </span>
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="truncate">{c.requested_by_name}</span>
                <span className="text-[12px] text-fg-muted">{formatDateTime(c.created_at)}</span>
              </span>
              <span className="text-[12px] text-fg-muted">
                {c.status === "completed"
                  ? c.reviewed?.meets_pass
                    ? t("brief.score.meets")
                    : t("brief.score.below")
                  : c.status === "failed"
                    ? t("brief.failed.title")
                    : t("brief.running")}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </Card>
  );
}
