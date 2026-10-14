import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft, ClipboardCheck, Sparkles } from "lucide-react";
import type { ReactNode } from "react";
import { finished, useBriefChecks } from "../../api/brief";
import { projectDocumentKinds } from "../../api/client";
import { useClients, useDocuments, useProject, useReference } from "../../api/queries";
import { usePercent } from "../../components/brief/score";
import { DocumentList, UploadDocument } from "../../components/documents";
import { PhaseTrack, ProjectStatus, UnitBadge } from "../../components/project-bits";
import { EmptyState, ErrorState } from "../../components/states";
import { buttonVariants } from "../../components/ui/button";
import { Card, Loading, PageHeader, SectionTitle, Skeleton } from "../../components/ui/layout";
import { Code, StatusDot } from "../../components/ui/status";
import { useI18n } from "../../i18n";

export const Route = createFileRoute("/projects/$code")({
  component: ProjectPage,
});

function ProjectPage() {
  const { code } = Route.useParams();
  const { t, formatDate, formatDateTime } = useI18n();
  const project = useProject(code);
  const reference = useReference();
  const clients = useClients();

  const back = (
    <Link
      to="/projects"
      className="group inline-flex items-center gap-2 self-start rounded-md text-[14px] text-fg-secondary outline-none transition-colors duration-150 hover:text-fg focus-visible:shadow-focus"
    >
      <ArrowLeft
        aria-hidden
        className="size-4 transition-transform duration-200 ease-out rtl:rotate-180 motion-safe:group-hover:-translate-x-0.5 motion-safe:rtl:group-hover:translate-x-0.5"
      />
      {t("project.back")}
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

  if (project.isPending) {
    return (
      <Loading className="gap-6">
        {back}
        <Skeleton className="h-10 w-80" />
        <Skeleton className="h-32 w-full" />
      </Loading>
    );
  }

  const p = project.data;
  const unit = reference.data?.units.find((u) => u.id === p.unit_id);
  const phases = (unit?.phases ?? []).map((phase) => ({ id: phase.id, label: phase.name }));
  const client = p.client_id ? clients.data?.find((c) => c.id === p.client_id) : undefined;

  return (
    <div className="flex flex-col gap-8">
      {back}
      <PageHeader
        eyebrow={<Code>{p.code}</Code>}
        title={p.title}
        actions={
          <Link
            to="/"
            search={{ project: p.code }}
            className={buttonVariants({ variant: "primary" })}
          >
            <Sparkles aria-hidden />
            {t("project.askAI")}
          </Link>
        }
        description={
          <span className="flex flex-wrap items-center gap-3">
            <UnitBadge name={unit?.name ?? ""} />
            <ProjectStatus status={p.status} live />
          </span>
        }
      />

      <Card className="flex flex-col gap-6 p-6">
        <SectionTitle>{t("project.phases")}</SectionTitle>
        {phases.length > 0 ? (
          <PhaseTrack phases={phases} current={p.phase_id} />
        ) : (
          <Skeleton className="h-12 w-full" />
        )}
      </Card>

      <Card className="flex flex-col gap-6 p-6">
        <SectionTitle>{t("project.details")}</SectionTitle>
        <dl className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
          <Detail label={t("project.client")}>
            {client ? (
              <span className="flex flex-col">
                <span>{client.name}</span>
                {client.name_ar ? (
                  <span lang="ar" dir="rtl" className="self-start text-[13px] text-fg-secondary">
                    {client.name_ar}
                  </span>
                ) : null}
              </span>
            ) : (
              t("project.none")
            )}
          </Detail>
          <Detail label={t("project.owner")}>
            {p.owner_id ? p.owner_id : t("project.unassigned")}
          </Detail>
          <Detail label={t("project.due")}>
            {p.due_on ? formatDate(p.due_on) : t("project.none")}
          </Detail>
          <Detail label={t("project.created")}>{formatDateTime(p.created_at)}</Detail>
        </dl>
      </Card>

      <BriefCheckCard code={p.code} />

      <ProjectDocuments code={p.code} />
    </div>
  );
}

function BriefCheckCard({ code }: { code: string }) {
  const { t, formatDateTime } = useI18n();
  const percent = usePercent();
  const checks = useBriefChecks(code);
  const latest = checks.data?.[0];
  const link = (
    <Link
      to="/projects/$code/brief"
      params={{ code }}
      className={buttonVariants({ variant: latest ? "secondary" : "primary", size: "sm" })}
    >
      <ClipboardCheck aria-hidden />
      {latest ? t("brief.open") : t("brief.start")}
    </Link>
  );
  return (
    <Card className="flex flex-col gap-4 p-6 sm:flex-row sm:items-center sm:justify-between">
      <div className="flex min-w-0 flex-col gap-1.5">
        <SectionTitle>{t("brief.title")}</SectionTitle>
        {checks.isPending ? (
          <Skeleton className="h-4 w-64" />
        ) : !latest ? (
          <p className="max-w-[60ch] text-[14px] text-fg-secondary">
            {t("brief.cardEmpty", { template: t("brief.template.none") })}
          </p>
        ) : !finished(latest.status) ? (
          <p className="flex items-center gap-2 text-[14px]">
            <StatusDot tone="blue" pulse />
            {t("brief.running.title")}
          </p>
        ) : latest.reviewed ? (
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[14px]">
            <span className="text-[20px] font-semibold tabular-nums">
              {percent(latest.reviewed.percent)}%
            </span>
            <span className="flex items-center gap-2">
              <StatusDot tone={latest.reviewed.meets_pass ? "green" : "orange"} />
              {t(latest.reviewed.meets_pass ? "brief.score.meets" : "brief.score.below")}
            </span>
          </p>
        ) : (
          <p className="flex items-center gap-2 text-[14px]">
            <StatusDot tone="red" />
            {t("brief.failed.title")}
          </p>
        )}
        {latest ? (
          <p className="text-[12px] text-fg-muted">
            {t("brief.latest", {
              date: formatDateTime(latest.created_at),
              name: latest.requested_by_name,
            })}
          </p>
        ) : null}
      </div>
      {link}
    </Card>
  );
}

function ProjectDocuments({ code }: { code: string }) {
  const { t } = useI18n();
  const docs = useDocuments({ project: code });
  return (
    <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_340px]">
      <Card className="overflow-hidden">
        <div className="px-4 pt-5 pb-3">
          <SectionTitle>{t("documents.title")}</SectionTitle>
        </div>
        {docs.isPending ? (
          <Loading className="gap-3 px-4 pb-5">
            <Skeleton className="h-4 w-64" />
          </Loading>
        ) : docs.isError ? (
          <div className="px-4 pb-5">
            <ErrorState error={docs.error} onRetry={() => docs.refetch()} />
          </div>
        ) : docs.data.length === 0 ? (
          <EmptyState title={t("documents.empty")} />
        ) : (
          <DocumentList documents={docs.data} canAddVersions />
        )}
      </Card>
      <Card className="flex flex-col gap-5 p-6">
        <SectionTitle>{t("documents.add")}</SectionTitle>
        <UploadDocument scope={{ project: code }} kinds={projectDocumentKinds} />
      </Card>
    </div>
  );
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="text-[13px] text-fg-secondary">{label}</dt>
      <dd className="text-[14px] text-fg">{children}</dd>
    </div>
  );
}
