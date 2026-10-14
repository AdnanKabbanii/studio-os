import * as m from "motion/react-m";
import type { CSSProperties } from "react";
import type { Status } from "../api/client";
import { useI18n } from "../i18n";
import { cn } from "../lib/cn";
import { ease } from "../lib/motion";
import { Rail } from "./ui/rail";
import { Badge, StatusDot, type Tone } from "./ui/status";

const statusTone: Record<Status, Tone> = {
  active: "green",
  on_hold: "orange",
  completed: "blue",
  cancelled: "gray",
};

export type PhaseStep = { id: string; label: string };

export function ProjectStatus({ status, live = false }: { status: Status; live?: boolean }) {
  const { t } = useI18n();
  return (
    <span className="inline-flex items-center gap-2">
      <StatusDot tone={statusTone[status]} pulse={live && status === "active"} />
      {t(`status.${status}` as const)}
    </span>
  );
}

export function UnitBadge({ name }: { name: string }) {
  return <Badge>{name}</Badge>;
}

export function PhaseCue({
  phases,
  current,
  delay = 0,
}: {
  phases: readonly PhaseStep[];
  current: string;
  delay?: number;
}) {
  const index = phases.findIndex((p) => p.id === current);
  const label = index >= 0 ? phases[index]?.label : "";
  return (
    <span className="flex min-w-0 flex-col gap-1.5">
      <span className="flex items-baseline justify-between gap-2 text-[13px]">
        <span className="truncate text-fg-secondary">{label}</span>
        {index >= 0 ? (
          <span className="shrink-0 font-mono text-[11px] text-fg-muted tabular-nums">
            <bdi dir="ltr">
              {index + 1}/{phases.length}
            </bdi>
          </span>
        ) : null}
      </span>
      {index >= 0 ? <Rail count={phases.length} current={index} delay={delay} /> : null}
    </span>
  );
}

export function PhaseTrack({ phases, current }: { phases: readonly PhaseStep[]; current: string }) {
  const { t } = useI18n();
  const currentIndex = phases.findIndex((p) => p.id === current);
  return (
    <div className="flex flex-col gap-5">
      <p className="text-[13px] text-fg-secondary">
        {t("project.phaseOf", { n: Math.max(currentIndex, 0) + 1, total: phases.length })}
      </p>
      <ol
        className="grid grid-cols-1 gap-x-1 gap-y-3 lg:grid-cols-(--phases)"
        style={{ "--phases": `repeat(${phases.length}, minmax(0, 1fr))` } as CSSProperties}
      >
        {phases.map((phase, i) => {
          const state = i < currentIndex ? "done" : i === currentIndex ? "current" : "todo";
          return (
            <li
              key={phase.id}
              aria-current={state === "current" ? "step" : undefined}
              className="flex items-center gap-3 lg:flex-col lg:items-stretch lg:gap-3"
            >
              <span className="relative h-8 w-1 shrink-0 rounded-full bg-rail lg:h-1.5 lg:w-auto">
                {state !== "todo" ? (
                  <m.span
                    initial={{ scale: 0, opacity: 0 }}
                    animate={{ scale: 1, opacity: 1 }}
                    transition={{ delay: 0.15 + i * 0.09, duration: 0.42, ease }}
                    className={cn(
                      "absolute inset-0 origin-top rounded-full lg:ltr:origin-left lg:rtl:origin-right",
                      state === "current" ? "bg-fg" : "bg-fg-muted/70",
                    )}
                  />
                ) : null}
                {state === "current" ? (
                  <m.span
                    aria-hidden
                    initial={{ opacity: 0 }}
                    animate={{ opacity: [0, 1, 0.55] }}
                    transition={{ delay: 0.15 + i * 0.09 + 0.3, duration: 1.1, ease }}
                    className="absolute inset-0 rounded-full shadow-glow"
                  />
                ) : null}
              </span>
              <span className="flex min-w-0 items-baseline gap-2 lg:flex-col lg:gap-0.5 lg:pe-2">
                <span className="font-mono text-[11px] text-fg-muted tabular-nums">{i + 1}</span>
                <span
                  className={cn(
                    "text-[13px] leading-[18px]",
                    state === "current" && "font-medium text-fg",
                    state === "done" && "text-fg-secondary",
                    state === "todo" && "text-fg-muted",
                  )}
                >
                  {phase.label}
                </span>
              </span>
            </li>
          );
        })}
      </ol>
    </div>
  );
}
