import * as m from "motion/react-m";
import { cn } from "../../lib/cn";
import { ease } from "../../lib/motion";

export function Rail({
  count,
  current,
  delay = 0,
  className,
  segmentClassName,
}: {
  count: number;
  current: number;
  delay?: number;
  className?: string;
  segmentClassName?: string;
}) {
  return (
    <span aria-hidden className={cn("flex w-full gap-[3px]", className)}>
      {Array.from({ length: count }, (_, i) => {
        const lit = i === current;
        return (
          <span
            // biome-ignore lint/suspicious/noArrayIndexKey: segments are positional and never reorder
            key={i}
            className={cn("relative h-1 flex-1 rounded-full bg-rail", segmentClassName)}
          >
            {i <= current ? (
              <m.span
                initial={{ scaleX: 0, opacity: 0 }}
                animate={{ scaleX: 1, opacity: 1 }}
                transition={{ delay: delay + i * 0.045, duration: 0.3, ease }}
                className={cn(
                  "absolute inset-0 rounded-full ltr:origin-left rtl:origin-right",
                  lit ? "bg-fg shadow-[0_0_10px_var(--glow)]" : "bg-fg-muted/70",
                )}
              />
            ) : null}
          </span>
        );
      })}
    </span>
  );
}
