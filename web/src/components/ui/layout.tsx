import type { ReactNode } from "react";
import { useI18n } from "../../i18n";
import { cn } from "../../lib/cn";

export function Card({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn("rounded-xl bg-surface shadow-border", className)}>{children}</div>;
}

export function PageHeader({
  title,
  description,
  eyebrow,
  actions,
}: {
  title: ReactNode;
  description?: ReactNode;
  eyebrow?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-6 sm:flex-row sm:items-end sm:justify-between">
      <div className="flex min-w-0 flex-col gap-2">
        {eyebrow ? <div className="text-fg-secondary">{eyebrow}</div> : null}
        <h1 className="text-[24px] leading-8 font-semibold text-balance sm:text-[32px] sm:leading-10 ltr:tracking-[-0.04em]">
          {title}
        </h1>
        {description ? <div className="text-[14px] text-fg-secondary">{description}</div> : null}
      </div>
      {actions ? <div className="flex shrink-0 gap-3">{actions}</div> : null}
    </div>
  );
}

export function SectionTitle({ children }: { children: ReactNode }) {
  return (
    <h2 className="text-[14px] leading-5 font-medium text-fg ltr:tracking-[-0.02em]">{children}</h2>
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn("skeleton rounded-md motion-safe:animate-shimmer", className)} />;
}

export function Loading({ className, children }: { className?: string; children: ReactNode }) {
  const { t } = useI18n();
  return (
    <div role="status" className={cn("flex flex-col", className)}>
      <span className="sr-only">{t("common.loading")}</span>
      {children}
    </div>
  );
}
