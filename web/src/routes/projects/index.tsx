import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import { useMemo } from "react";
import { isStatus, type Status, statusKeys } from "../../api/client";
import { type ProjectFilters, useClients, useProjects, useReference } from "../../api/queries";
import { PhaseCue, ProjectStatus, UnitBadge } from "../../components/project-bits";
import { EmptyState, ErrorState } from "../../components/states";
import { buttonVariants } from "../../components/ui/button";
import { Select } from "../../components/ui/field";
import { Highlight, useHover } from "../../components/ui/highlight";
import { Card, Loading, PageHeader, Skeleton } from "../../components/ui/layout";
import { Rail } from "../../components/ui/rail";
import { Code } from "../../components/ui/status";
import { useI18n } from "../../i18n";
import { cn } from "../../lib/cn";
import { ease, spring, stagger } from "../../lib/motion";

export const Route = createFileRoute("/projects/")({
  validateSearch: (search: Record<string, unknown>): ProjectFilters => ({
    ...(typeof search.unit_id === "string" && search.unit_id !== ""
      ? { unit_id: search.unit_id }
      : {}),
    ...(isStatus(search.status) ? { status: search.status } : {}),
  }),
  component: ProjectsPage,
});

const columns =
  "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1.5 px-4 py-3.5 md:grid-cols-[120px_minmax(0,1fr)_72px_minmax(0,200px)_120px_104px]";

function ProjectsPage() {
  const { t, formatDate } = useI18n();
  const filters = Route.useSearch();
  const navigate = useNavigate({ from: "/projects/" });
  const projects = useProjects(filters);
  const clients = useClients();
  const reference = useReference();
  const hover = useHover<string>();
  const clientNames = useMemo(
    () => new Map((clients.data ?? []).map((c) => [c.id, c.name])),
    [clients.data],
  );
  const units = reference.data?.units ?? [];
  const filtered = Boolean(filters.unit_id || filters.status);

  const setUnit = (unit: string | undefined) =>
    navigate({
      search: ({ status }) => ({
        ...(status ? { status } : {}),
        ...(unit ? { unit_id: unit } : {}),
      }),
    });
  const setStatus = (status: Status | undefined) =>
    navigate({
      search: ({ unit_id }) => ({
        ...(unit_id ? { unit_id } : {}),
        ...(status ? { status } : {}),
      }),
    });

  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        title={t("projects.title")}
        description={t("projects.subtitle")}
        actions={
          <Link to="/projects/new" className={buttonVariants({ variant: "primary" })}>
            <Plus aria-hidden />
            {t("projects.new")}
          </Link>
        }
      />

      <div className="flex flex-wrap items-center gap-3">
        <fieldset className="flex h-10 items-center gap-1 rounded-md bg-surface p-1 shadow-border">
          <legend className="sr-only">{t("projects.filter.unit")}</legend>
          {([undefined, ...units.map((u) => u.id)] as const).map((unit) => {
            const selected = filters.unit_id === unit;
            return (
              <label
                key={unit ?? "all"}
                className={cn(
                  "relative isolate flex h-8 cursor-pointer items-center rounded-[4px] px-3 text-[14px] transition-colors duration-150 has-focus-visible:shadow-focus",
                  selected ? "text-fg" : "text-fg-secondary hover:text-fg",
                )}
              >
                {selected ? (
                  <m.span
                    layoutId="entity-filter"
                    transition={spring}
                    className="absolute inset-0 -z-10 rounded-[4px] bg-hover shadow-[inset_0_0_0_1px_var(--line-soft)]"
                  />
                ) : null}
                <input
                  type="radio"
                  name="unit-filter"
                  className="sr-only"
                  checked={selected}
                  onChange={() => setUnit(unit)}
                />
                {unit ? (units.find((u) => u.id === unit)?.name ?? "") : t("projects.filter.all")}
              </label>
            );
          })}
        </fieldset>
        <div className="w-44">
          <Select
            aria-label={t("projects.filter.status")}
            value={filters.status ?? ""}
            onChange={(e) => setStatus(isStatus(e.target.value) ? e.target.value : undefined)}
          >
            <option value="">{t("projects.filter.anyStatus")}</option>
            {(Object.keys(statusKeys) as Status[]).map((status) => (
              <option key={status} value={status}>
                {t(`status.${status}` as const)}
              </option>
            ))}
          </Select>
        </div>
      </div>

      {projects.isError ? (
        <ErrorState error={projects.error} onRetry={() => projects.refetch()} />
      ) : (
        <Card className="overflow-hidden">
          <div
            aria-hidden
            className={cn(columns, "hidden py-3 text-[12px] text-fg-muted shadow-divider md:grid")}
          >
            <span>{t("projects.column.code")}</span>
            <span>{t("projects.column.title")}</span>
            <span>{t("projects.column.unit")}</span>
            <span>{t("projects.column.phase")}</span>
            <span>{t("projects.column.status")}</span>
            <span>{t("projects.column.due")}</span>
          </div>

          {projects.isPending ? (
            <Loading>
              {[0, 1, 2].map((i) => (
                <div key={i} className={cn(columns, "shadow-divider")}>
                  <Skeleton className="h-4 w-24" />
                  <Skeleton className="h-4 w-48" />
                </div>
              ))}
            </Loading>
          ) : projects.data.length === 0 ? (
            filtered ? (
              <EmptyState
                title={t("projects.empty.filtered")}
                action={
                  <Link to="/projects" search={{}} className={buttonVariants({ size: "sm" })}>
                    {t("projects.empty.clear")}
                  </Link>
                }
              />
            ) : (
              <EmptyState
                visual={<Rail count={9} current={0} delay={0.3} className="w-40" />}
                title={t("projects.empty.title")}
                body={t("projects.empty.body")}
                action={
                  <Link
                    to="/projects/new"
                    className={buttonVariants({ variant: "primary", size: "sm" })}
                  >
                    <Plus aria-hidden />
                    {t("projects.new")}
                  </Link>
                }
              />
            )
          ) : (
            <ul
              aria-label={t("projects.list")}
              onPointerLeave={hover.clear}
              className={cn(
                "py-1 transition-opacity duration-200",
                projects.isPlaceholderData && "opacity-60",
              )}
            >
              <AnimatePresence mode="popLayout">
                {projects.data.map((p, i) => {
                  const client = p.client_id ? clientNames.get(p.client_id) : undefined;
                  const unit = units.find((u) => u.id === p.unit_id);
                  const phases = (unit?.phases ?? []).map((phase) => ({
                    id: phase.id,
                    label: phase.name,
                  }));
                  return (
                    <m.li
                      key={p.id}
                      layout="position"
                      initial={{ opacity: 0, y: 6 }}
                      animate={{
                        opacity: 1,
                        y: 0,
                        transition: { delay: stagger(i), duration: 0.3, ease },
                      }}
                      exit={{ opacity: 0, transition: { duration: 0.15 } }}
                      transition={spring}
                      className="shadow-divider last:shadow-none"
                    >
                      <Link
                        to="/projects/$code"
                        params={{ code: p.code }}
                        {...hover.target(p.id)}
                        className={cn(
                          columns,
                          "relative isolate rounded-lg outline-none focus-visible:shadow-focus",
                        )}
                      >
                        <AnimatePresence>
                          {hover.hovered === p.id ? (
                            <Highlight layoutId="project-row" className="inset-x-1.5 inset-y-0.5" />
                          ) : null}
                        </AnimatePresence>
                        <Code className="text-fg-secondary">{p.code}</Code>
                        <span className="col-start-1 row-start-2 min-w-0 md:col-start-auto md:row-start-auto">
                          <span className="block truncate font-medium">{p.title}</span>
                          {client ? (
                            <span className="block truncate text-[13px] text-fg-secondary">
                              {client}
                            </span>
                          ) : null}
                        </span>
                        <span className="hidden md:block">
                          <UnitBadge name={unit?.name ?? ""} />
                        </span>
                        <span className="col-span-2 row-start-3 md:col-span-1 md:row-start-auto">
                          {phases.length > 0 ? (
                            <PhaseCue
                              phases={phases}
                              current={p.phase_id}
                              delay={stagger(i) + 0.15}
                            />
                          ) : null}
                        </span>
                        <span className="row-span-2 self-start md:row-span-1 md:self-auto">
                          <ProjectStatus status={p.status} />
                        </span>
                        <span className="hidden text-fg-secondary tabular-nums md:block">
                          {p.due_on ? formatDate(p.due_on) : t("project.none")}
                        </span>
                      </Link>
                    </m.li>
                  );
                })}
              </AnimatePresence>
            </ul>
          )}
        </Card>
      )}
    </div>
  );
}
