import * as m from "motion/react-m";
import { type PointerEvent, useCallback, useState } from "react";
import { cn } from "../../lib/cn";
import { spring } from "../../lib/motion";

export function useHover<T extends string>() {
  const [hovered, setHovered] = useState<T | null>(null);
  const target = useCallback(
    (id: T) => ({
      onPointerEnter: (event: PointerEvent) => {
        if (event.pointerType === "mouse") setHovered(id);
      },
    }),
    [],
  );
  const clear = useCallback(() => setHovered(null), []);
  return { hovered, target, clear };
}

export function Highlight({ layoutId, className }: { layoutId: string; className?: string }) {
  return (
    <m.span
      aria-hidden
      layoutId={layoutId}
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ ...spring, opacity: { duration: 0.15 } }}
      className={cn("pointer-events-none absolute -z-10 rounded-lg bg-hover", className)}
    />
  );
}
