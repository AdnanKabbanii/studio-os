import { ChevronDown } from "lucide-react";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import type { ComponentProps, ReactNode } from "react";
import { cn } from "../../lib/cn";
import { ease } from "../../lib/motion";
import { StatusDot } from "./status";

const control =
  "w-full rounded-md bg-surface text-[14px] text-fg shadow-border outline-none transition-shadow duration-150 ease-out placeholder:text-fg-muted hover:shadow-[0_0_0_1px_var(--fg-muted)] focus-visible:shadow-focus aria-invalid:shadow-[0_0_0_1px_var(--red)] disabled:bg-recessed disabled:text-fg-muted";

export function Input({ className, ...props }: ComponentProps<"input">) {
  return <input className={cn(control, "h-10 px-3", className)} {...props} />;
}

export function Textarea({ className, ...props }: ComponentProps<"textarea">) {
  return <textarea className={cn(control, "resize-y px-3 py-2 leading-6", className)} {...props} />;
}

export function Select({ className, children, ...props }: ComponentProps<"select">) {
  return (
    <div className="relative">
      <select
        className={cn(control, "h-10 cursor-pointer appearance-none ps-3 pe-9", className)}
        {...props}
      >
        {children}
      </select>
      <ChevronDown
        aria-hidden
        className="pointer-events-none absolute end-3 top-1/2 size-4 -translate-y-1/2 text-fg-muted"
      />
    </div>
  );
}

export function Field({
  id,
  label,
  hint,
  error,
  children,
}: {
  id: string;
  label: string;
  hint?: string;
  error?: string | undefined;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={id} className="text-[14px] font-medium text-fg">
        {label}
        {hint ? <span className="ms-1.5 font-normal text-fg-muted">({hint})</span> : null}
      </label>
      {children}
      <AnimatePresence initial={false}>
        {error ? (
          <m.p
            key="error"
            id={`${id}-error`}
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.22, ease }}
            className="overflow-hidden text-[13px] text-fg"
          >
            <span className="flex items-center gap-2 pt-0.5">
              <StatusDot tone="red" />
              {error}
            </span>
          </m.p>
        ) : null}
      </AnimatePresence>
    </div>
  );
}
