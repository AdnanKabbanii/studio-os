import { createFileRoute, useNavigate } from "@tanstack/react-router";
import * as m from "motion/react-m";
import { type ReactNode, useMemo } from "react";
import { assistantRoutePrefix, useAssistants } from "../api/assistants";
import type { Usage } from "../api/client";
import { useReference, useUsage } from "../api/queries";
import { ErrorState } from "../components/states";
import { Card, Loading, PageHeader, SectionTitle, Skeleton } from "../components/ui/layout";
import { Code } from "../components/ui/status";
import { isMessageKey, useI18n } from "../i18n";
import { cn } from "../lib/cn";
import { ease, stagger } from "../lib/motion";
import { localName } from "../lib/names";
import {
  type DateRange,
  datesIn,
  isPeriod,
  type Period,
  periods,
  rangeFor,
  todayIn,
} from "../lib/periods";

export const Route = createFileRoute("/usage")({
  validateSearch: (search: Record<string, unknown>): { period?: Period } =>
    isPeriod(search.period) && search.period !== "this_month" ? { period: search.period } : {},
  component: UsagePage,
});

const th = "px-4 py-2.5 text-start text-[12px] font-normal text-fg-secondary";
const td = "px-4 py-3 align-middle";
const table =
  "w-full border-separate border-spacing-0 text-[14px] [&_td]:shadow-divider [&_tr:last-child_td]:shadow-none [&_th]:shadow-divider";

function UsagePage() {
  const { t, locale, formatList } = useI18n();
  const { period = "this_month" } = Route.useSearch();
  const navigate = useNavigate({ from: "/usage" });
  const timeZone = useReference().data?.settings.timezone ?? "UTC";
  const range = useMemo(() => rangeFor(period, timeZone), [period, timeZone]);
  const usage = useUsage(range);

  const subtitle = usage.data
    ? usage.data.scope === "department"
      ? t("usage.subtitle.department", {
          departments: formatList(usage.data.departments.map((d) => localName(d, locale))),
        })
      : t(`usage.subtitle.${usage.data.scope}` as const)
    : undefined;

  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        title={t("usage.title")}
        description={subtitle}
        actions={
          <PeriodPicker
            value={period}
            onChange={(next) => navigate({ search: next === "this_month" ? {} : { period: next } })}
          />
        }
      />

      {usage.isError ? (
        <ErrorState error={usage.error} onRetry={() => usage.refetch()} />
      ) : usage.isPending ? (
        <Loading className="gap-6">
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            {[0, 1, 2, 3].map((i) => (
              <Skeleton key={i} className="h-28" />
            ))}
          </div>
          <Skeleton className="h-48 w-full" />
        </Loading>
      ) : (
        <Report data={usage.data} range={range} />
      )}
    </div>
  );
}

function PeriodPicker({ value, onChange }: { value: Period; onChange: (p: Period) => void }) {
  const { t } = useI18n();
  return (
    <fieldset className="flex h-10 items-center gap-1 rounded-md bg-surface p-1 shadow-border">
      <legend className="sr-only">{t("usage.period")}</legend>
      {periods.map((p) => (
        <label
          key={p}
          className={cn(
            "flex h-8 cursor-pointer items-center rounded-[4px] px-3 text-[14px] whitespace-nowrap has-focus-visible:shadow-focus",
            value === p ? "bg-recessed text-fg" : "text-fg-secondary hover:text-fg",
          )}
        >
          <input
            type="radio"
            name="usage-period"
            className="sr-only"
            checked={value === p}
            onChange={() => onChange(p)}
          />
          {t(`usage.period.${p}` as const)}
        </label>
      ))}
    </fieldset>
  );
}

function Report({ data, range }: { data: Usage; range: DateRange }) {
  const { t, formatUSD, formatNumber, formatCompact, formatDate } = useI18n();
  const totals = data.totals;
  const self = data.scope === "self";
  const timeZone = useReference().data?.settings.timezone ?? "UTC";
  const showProjection =
    totals.projected_cost_usd !== totals.cost_usd && todayIn(timeZone) <= range.to;
  const inputTokens = totals.input_tokens + totals.cache_write_tokens + totals.cache_read_tokens;

  return (
    <div className="flex flex-col gap-6">
      <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat
          index={0}
          label={t("usage.stat.cost")}
          value={formatUSD(totals.cost_usd)}
          detail={
            showProjection
              ? t("usage.stat.projected", {
                  amount: formatUSD(totals.projected_cost_usd),
                  date: formatDate(range.to),
                })
              : undefined
          }
        />
        <Stat
          index={1}
          label={t("usage.stat.calls")}
          value={formatNumber(totals.calls)}
          detail={t("usage.stat.callsDetail", {
            failed: formatNumber(totals.failed),
            refused: formatNumber(totals.refused),
          })}
        />
        {self ? (
          <Stat
            index={2}
            label={t("usage.stat.activeDays")}
            value={formatNumber(data.by_user[0]?.active_days ?? 0)}
          />
        ) : (
          <Stat
            index={2}
            label={t("usage.stat.people")}
            value={formatNumber(totals.active_users)}
            detail={t("usage.stat.perPerson", {
              amount: formatUSD(totals.cost_per_active_user_usd),
            })}
          />
        )}
        <Stat
          index={3}
          label={t("usage.stat.tokens")}
          value={formatCompact(inputTokens + totals.output_tokens)}
          detail={t("usage.stat.tokensDetail", {
            input: formatCompact(inputTokens),
            output: formatCompact(totals.output_tokens),
            cached: formatCompact(totals.cache_read_tokens),
          })}
        />
      </dl>

      <DailyCost data={data} range={range} />

      {self ? null : <People data={data} />}
      <Features data={data} />
      {self ? null : <Breakdowns data={data} />}

      <p className="text-[13px] text-fg-muted">{t("usage.note")}</p>
    </div>
  );
}

function Stat({
  index,
  label,
  value,
  detail,
}: {
  index: number;
  label: string;
  value: string;
  detail?: string | undefined;
}) {
  return (
    <m.div
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.32, ease, delay: stagger(index, 0.04) }}
      className="flex flex-col gap-1.5 rounded-xl bg-surface p-5 shadow-border"
    >
      <dt className="text-[13px] text-fg-secondary">{label}</dt>
      <dd className="text-[28px] leading-9 font-semibold tabular-nums ltr:tracking-[-0.03em]">
        {value}
      </dd>
      {detail ? <dd className="text-[13px] text-fg-muted">{detail}</dd> : null}
    </m.div>
  );
}

function DailyCost({ data, range }: { data: Usage; range: DateRange }) {
  const { t, formatUSD, formatDate } = useI18n();
  const today = todayIn(useReference().data?.settings.timezone ?? "UTC");
  const costs = new Map(data.by_day.map((d) => [d.day, Number(d.cost_usd)]));
  const days = datesIn(range);
  const peak = Math.max(0, ...costs.values());

  return (
    <Card className="flex flex-col gap-5 p-6">
      <div className="flex items-baseline justify-between gap-4">
        <SectionTitle>{t("usage.daily")}</SectionTitle>
        {peak > 0 ? (
          <span className="text-[13px] text-fg-muted tabular-nums">
            {t("usage.daily.peak", { amount: formatUSD(String(peak)) })}
          </span>
        ) : null}
      </div>
      {data.by_day.length === 0 ? (
        <p className="py-8 text-center text-fg-secondary">{t("usage.daily.empty")}</p>
      ) : (
        <>
          <ul className="flex h-32 items-end gap-[3px]">
            {days.map((day, i) => {
              const cost = costs.get(day) ?? 0;
              const share = peak > 0 ? cost / peak : 0;
              return (
                <li key={day} className="flex h-full flex-1 items-end">
                  {day <= today ? (
                    <span className="sr-only">
                      {formatDate(day)}: {formatUSD(String(cost))}
                    </span>
                  ) : null}
                  <m.span
                    aria-hidden
                    title={`${formatDate(day)} · ${formatUSD(String(cost))}`}
                    initial={{ scaleY: 0 }}
                    animate={{ scaleY: 1 }}
                    transition={{ duration: 0.4, ease, delay: stagger(i, 0.012, 31) }}
                    style={{ height: `${Math.max(share * 100, 2)}%` }}
                    className={cn(
                      "block w-full origin-bottom rounded-[3px]",
                      cost > 0 ? "bg-fg" : day > today ? "bg-rail/40" : "bg-rail",
                    )}
                  />
                </li>
              );
            })}
          </ul>
          <div className="flex justify-between text-[12px] text-fg-muted">
            <span>{formatDate(range.from)}</span>
            <span>{formatDate(range.to)}</span>
          </div>
        </>
      )}
    </Card>
  );
}

function ShareBar({ share }: { share: number }) {
  return (
    <span aria-hidden className="block h-1 w-16 overflow-hidden rounded-full bg-rail">
      <m.span
        initial={{ width: 0 }}
        animate={{ width: `${Math.round(share * 100)}%` }}
        transition={{ duration: 0.5, ease }}
        className="block h-full rounded-full bg-fg"
      />
    </span>
  );
}

function People({ data }: { data: Usage }) {
  const { t, locale, formatUSD, formatNumber, formatCompact } = useI18n();
  const total = Number(data.totals.cost_usd);
  const share = (cost: string) => (total > 0 ? Number(cost) / total : 0);
  const automated = data.scope === "all" && data.totals.automated_calls > 0;

  return (
    <Card className="overflow-hidden">
      <div className="px-4 pt-5 pb-3">
        <SectionTitle>{t("usage.people")}</SectionTitle>
      </div>
      {data.by_user.length === 0 && !automated ? (
        <p className="px-4 pb-6 text-fg-secondary">{t("usage.people.empty")}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className={table}>
            <thead>
              <tr>
                <th className={th}>{t("usage.people.person")}</th>
                <th className={cn(th, "hidden text-end sm:table-cell")}>
                  {t("usage.people.activeDays")}
                </th>
                <th className={cn(th, "hidden text-end sm:table-cell")}>
                  {t("usage.people.calls")}
                </th>
                <th className={cn(th, "hidden text-end md:table-cell")}>
                  {t("usage.people.tokens")}
                </th>
                <th className={cn(th, "text-end")}>{t("usage.people.cost")}</th>
              </tr>
            </thead>
            <tbody>
              {data.by_user.map((u) => (
                <tr key={u.user_id}>
                  <td className={td}>
                    <span className="flex flex-col">
                      <span className="font-medium">{u.display_name}</span>
                      <span className="text-[13px] text-fg-secondary">
                        {t(`role.${u.role}` as const)}
                        {u.department_name
                          ? ` · ${localName({ name: u.department_name, name_ar: u.department_name_ar }, locale)}`
                          : ""}
                      </span>
                    </span>
                  </td>
                  <td className={cn(td, "hidden text-end tabular-nums sm:table-cell")}>
                    {formatNumber(u.active_days)}
                  </td>
                  <td className={cn(td, "hidden text-end tabular-nums sm:table-cell")}>
                    {formatNumber(u.calls)}
                  </td>
                  <td
                    className={cn(
                      td,
                      "hidden text-end text-fg-secondary tabular-nums md:table-cell",
                    )}
                  >
                    {formatCompact(u.input_tokens)} / {formatCompact(u.output_tokens)}
                  </td>
                  <td className={td}>
                    <span className="flex items-center justify-end gap-3 tabular-nums">
                      <ShareBar share={share(u.cost_usd)} />
                      {formatUSD(u.cost_usd)}
                    </span>
                  </td>
                </tr>
              ))}
              {automated ? (
                <tr>
                  <td className={td}>
                    <span className="flex flex-col">
                      <span className="font-medium">{t("usage.automated")}</span>
                      <span className="text-[13px] text-fg-secondary">
                        {t("usage.automated.detail")}
                      </span>
                    </span>
                  </td>
                  <td className={cn(td, "hidden sm:table-cell")} />
                  <td className={cn(td, "hidden text-end tabular-nums sm:table-cell")}>
                    {formatNumber(data.totals.automated_calls)}
                  </td>
                  <td className={cn(td, "hidden md:table-cell")} />
                  <td className={td}>
                    <span className="flex items-center justify-end gap-3 tabular-nums">
                      <ShareBar share={share(data.totals.automated_cost_usd)} />
                      {formatUSD(data.totals.automated_cost_usd)}
                    </span>
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

function FeatureName({ route }: { route: string }): ReactNode {
  const { t, locale } = useI18n();
  const assistants = useAssistants(true);
  const key = `route.${route}`;
  if (isMessageKey(key)) return t(key);
  if (route.startsWith(assistantRoutePrefix)) {
    const assistantKey = route.slice(assistantRoutePrefix.length);
    const a = assistants.data?.find((x) => x.key === assistantKey);
    return t("route.assistant", { name: a ? localName(a, locale) : assistantKey });
  }
  return <Code>{route}</Code>;
}

function Features({ data }: { data: Usage }) {
  const { t, formatUSD, formatNumber } = useI18n();
  return (
    <Card className="overflow-hidden">
      <div className="px-4 pt-5 pb-3">
        <SectionTitle>{t("usage.features")}</SectionTitle>
      </div>
      {data.by_route.length === 0 ? (
        <p className="px-4 pb-6 text-fg-secondary">{t("usage.features.empty")}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className={table}>
            <thead>
              <tr>
                <th className={th}>{t("usage.features.feature")}</th>
                <th className={cn(th, "hidden text-end sm:table-cell")}>
                  {t("usage.features.calls")}
                </th>
                <th className={cn(th, "hidden text-end sm:table-cell")}>
                  {t("usage.features.failed")}
                </th>
                <th className={cn(th, "hidden text-end md:table-cell")}>
                  {t("usage.features.latency")}
                </th>
                <th className={cn(th, "text-end")}>{t("usage.features.cost")}</th>
              </tr>
            </thead>
            <tbody>
              {data.by_route.map((r) => (
                <tr key={`${r.route}/${r.model}`}>
                  <td className={td}>
                    <span className="flex flex-col">
                      <span className="font-medium">
                        <FeatureName route={r.route} />
                      </span>
                      <Code className="text-[12px] font-normal text-fg-muted">{r.model}</Code>
                    </span>
                  </td>
                  <td className={cn(td, "hidden text-end tabular-nums sm:table-cell")}>
                    {formatNumber(r.calls)}
                  </td>
                  <td className={cn(td, "hidden text-end tabular-nums sm:table-cell")}>
                    {formatNumber(r.failed)}
                  </td>
                  <td
                    className={cn(
                      td,
                      "hidden text-end text-fg-secondary tabular-nums md:table-cell",
                    )}
                  >
                    {t("usage.seconds", { n: formatNumber(r.median_latency_ms / 1000, 1) })}
                  </td>
                  <td className={cn(td, "text-end tabular-nums")}>{formatUSD(r.cost_usd)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

type BreakdownRow = { key: string; label: string; calls: number; cost: string };

function Breakdowns({ data }: { data: Usage }) {
  const { t, locale } = useI18n();
  const departments: BreakdownRow[] = data.by_department.map((d) => ({
    key: d.department_id ?? "none",
    label: d.name
      ? localName({ name: d.name, name_ar: d.name_ar }, locale)
      : t("usage.department.none"),
    calls: d.calls,
    cost: d.cost_usd,
  }));
  const units: BreakdownRow[] = data.by_unit.map((e) => ({
    key: e.unit_id ?? "none",
    label: e.name ? localName({ name: e.name, name_ar: e.name_ar }, locale) : t("usage.unit.none"),
    calls: e.calls,
    cost: e.cost_usd,
  }));
  const showUnits = data.scope === "all" && units.length > 0;
  if (departments.length === 0 && !showUnits) return null;
  return (
    <div className={cn("grid grid-cols-1 gap-6", showUnits && "lg:grid-cols-2")}>
      {departments.length > 0 ? (
        <Breakdown title={t("usage.departments")} rows={departments} total={data.totals.cost_usd} />
      ) : null}
      {showUnits ? (
        <Breakdown title={t("usage.units")} rows={units} total={data.totals.cost_usd} />
      ) : null}
    </div>
  );
}

function Breakdown({ title, rows, total }: { title: string; rows: BreakdownRow[]; total: string }) {
  const { formatUSD, formatNumber } = useI18n();
  const sum = Number(total);
  return (
    <Card className="flex flex-col gap-4 p-6">
      <SectionTitle>{title}</SectionTitle>
      <ul className="flex flex-col gap-3">
        {rows.map((r) => (
          <li key={r.key} className="flex items-center justify-between gap-4">
            <span className="min-w-0 truncate">{r.label}</span>
            <span className="flex shrink-0 items-center gap-3 tabular-nums">
              <span className="text-[13px] text-fg-muted">{formatNumber(r.calls)}</span>
              <ShareBar share={sum > 0 ? Number(r.cost) / sum : 0} />
              {formatUSD(r.cost)}
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}
