import { domMax, LazyMotion, MotionConfig, type Transition } from "motion/react";
import type { ReactNode } from "react";
import { flushSync } from "react-dom";

export const ease = [0.22, 1, 0.36, 1] as const;

export const spring: Transition = { type: "spring", stiffness: 520, damping: 42, mass: 0.9 };

export const enter = {
  initial: { opacity: 0, y: 4 },
  animate: { opacity: 1, y: 0 },
  transition: { duration: 0.28, ease },
} as const;

export function stagger(index: number, step = 0.035, cap = 12) {
  return Math.min(index, cap) * step;
}

export function MotionProvider({ children }: { children: ReactNode }) {
  return (
    <LazyMotion features={domMax} strict>
      <MotionConfig reducedMotion="user">{children}</MotionConfig>
    </LazyMotion>
  );
}

export function prefersReducedMotion() {
  return (
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  );
}

export function withViewTransition(update: () => void, rootClass?: string) {
  if (typeof document.startViewTransition !== "function" || prefersReducedMotion()) {
    update();
    return undefined;
  }
  const root = document.documentElement;
  if (rootClass) root.classList.add(rootClass);
  const transition = document.startViewTransition(() => flushSync(update));
  transition.finished
    .catch(() => undefined)
    .finally(() => {
      if (rootClass) root.classList.remove(rootClass);
    });
  return transition;
}
