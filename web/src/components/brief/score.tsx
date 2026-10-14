import * as m from "motion/react-m";
import type { BriefCheck, BriefItemStatus, BriefScore } from "../../api/brief";
import { useI18n } from "../../i18n";
import { cn } from "../../lib/cn";
import { ease } from "../../lib/motion";
import { Card } from "../ui/layout";
import { StatusDot, type Tone } from "../ui/status";

export const statusTone: Record<BriefItemStatus, Tone> = {
  present: "green",
  unclear: "orange",
  missing: "red",
  not_applicable: "gray",
};

export function StatusLabel({ status }: { status: BriefItemStatus }) {
  const { t } = useI18n();
  return (
    <span className="inline-flex items-center gap-1.5 text-[13px] whitespace-nowrap text-fg-secondary">
      <StatusDot tone={statusTone[status]} />
      {t(`brief.status.${status}` as const)}
    </span>
  );
}

const order: Record<BriefItemStatus, number> = {
  present: 0,
  unclear: 1,
  missing: 2,
  not_applicable: 3,
};

// One segment per field, filled ones first, with a tick where the gate's threshold falls among the
// fields that apply. It lights up once, on load: the page's one orchestrated moment.
export function FieldRail({
  statuses,
  threshold,
  className,
}: {
  statuses: BriefItemStatus[];
  threshold: number;
  className?: string;
}) {
  const sorted = [...statuses].sort((a, b) => order[a] - order[b]);
  const applicable = sorted.filter((s) => s !== "not_applicable").length;
  const tick = sorted.length > 0 ? ((threshold / 100) * applicable * 100) / sorted.length : 0;
  return (
    <div aria-hidden className={cn("relative pt-2", className)}>
      <span className="flex w-full gap-[3px]">
        {sorted.map((s, i) => (
          <span
            // biome-ignore lint/suspicious/noArrayIndexKey: segments are positional
            key={i}
            className={cn(
              "relative h-2 flex-1 rounded-full",
              s === "not_applicable"
                ? "bg-transparent shadow-[inset_0_0_0_1px_var(--line)]"
                : "bg-rail",
            )}
          >
            {s === "present" || s === "unclear" ? (
              <m.span
                initial={{ scaleX: 0, opacity: 0 }}
                animate={{ scaleX: 1, opacity: 1 }}
                transition={{ delay: 0.15 + Math.min(i, 30) * 0.025, duration: 0.3, ease }}
                className={cn(
                  "absolute inset-0 rounded-full ltr:origin-left rtl:origin-right",
                  s === "present" ? "bg-fg shadow-[0_0_10px_var(--glow)]" : "bg-fg-muted/50",
                )}
              />
            ) : null}
          </span>
        ))}
      </span>
      {applicable > 0 ? (
        <span
          className="absolute top-0 bottom-[-6px] w-0.5 rounded-full bg-fg-secondary"
          style={{ insetInlineStart: `calc(${tick}% - 1px)` }}
        />
      ) : null}
    </div>
  );
}

// Whole numbers stay whole; otherwise one decimal, so 85.2% never reads as a misleading 85%.
export function usePercent() {
  const { formatNumber } = useI18n();
  return (n: number) => formatNumber(n, Number.isInteger(n) ? 0 : 1);
}

export function ScoreCard({ check }: { check: BriefCheck & { reviewed: BriefScore } }) {
  const { t, locale } = useI18n();
  const percent = usePercent();
  const s = check.reviewed;
  const rs = check.template;
  const changed = check.found && check.found.filled !== s.filled;
  return (
    <Card className="flex flex-col gap-4 p-6">
      <div className="flex items-baseline justify-between gap-3">
        <span className="text-[13px] text-fg-secondary">{t("brief.score.label")}</span>
        <span className="text-[12px] text-fg-muted">
          {t(rs.threshold_inclusive ? "brief.score.gateInclusive" : "brief.score.gate", {
            percent: rs.threshold_percent,
          })}
        </span>
      </div>
      <p className="text-[44px] leading-none font-semibold tabular-nums ltr:tracking-[-0.04em]">
        {percent(s.percent)}
        <span className="text-[24px] text-fg-muted">%</span>
      </p>
      <FieldRail
        statuses={check.items.map((i) => i.status)}
        threshold={rs.threshold_percent}
        className="mt-1"
      />
      <div className="flex flex-col gap-1 text-[13px]">
        <span>{t("brief.score.counts", { filled: s.filled, applicable: s.applicable })}</span>
        <span className="text-fg-secondary">
          {t("brief.score.breakdown", {
            unclear: s.unclear,
            missing: s.missing,
            na: s.not_applicable,
          })}
        </span>
      </div>
      <p className="flex items-center gap-2 text-[14px] font-medium">
        <StatusDot tone={s.meets_pass ? "green" : "orange"} />
        {t(s.meets_pass ? "brief.score.meets" : "brief.score.below")}
      </p>
      {changed && check.found ? (
        <p className="text-[13px] text-fg-secondary">
          {t("brief.score.found", { percent: percent(check.found.percent) })}
        </p>
      ) : null}
      <div className="flex flex-col gap-2 rounded-lg bg-recessed px-3 py-2.5 text-[12px] leading-5 text-fg-secondary">
        <p>{locale === "ar" ? rs.name.ar : rs.name.en}</p>
        <p className="font-medium text-fg">{t("brief.score.people")}</p>
        <p className="text-fg-muted">{t("brief.score.method")}</p>
      </div>
    </Card>
  );
}
