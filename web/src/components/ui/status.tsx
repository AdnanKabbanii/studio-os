import type { ReactNode } from "react";
import { cn } from "../../lib/cn";

export type Tone = "green" | "orange" | "red" | "blue" | "gray";

const toneClass: Record<Tone, string> = {
  green: "bg-status-green text-status-green",
  orange: "bg-status-orange text-status-orange",
  red: "bg-status-red text-status-red",
  blue: "bg-status-blue text-status-blue",
  gray: "bg-status-gray text-status-gray",
};

export function StatusDot({
  tone,
  pulse = false,
  className,
}: {
  tone: Tone;
  pulse?: boolean;
  className?: string;
}) {
  return (
    <span
      aria-hidden
      className={cn(
        "inline-block size-2.5 shrink-0 rounded-full",
        toneClass[tone],
        pulse && "motion-safe:animate-tally",
        className,
      )}
    />
  );
}

export function Badge({ children }: { children: ReactNode }) {
  return (
    <span className="inline-flex h-6 items-center rounded-full bg-recessed px-2.5 text-[12px] text-fg-secondary shadow-[inset_0_0_0_1px_var(--line-soft)]">
      {children}
    </span>
  );
}

export function Code({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <bdi dir="ltr" className={cn("font-mono text-[13px] font-medium", className)}>
      {children}
    </bdi>
  );
}
