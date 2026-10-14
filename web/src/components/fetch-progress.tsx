import { useIsFetching, useIsMutating } from "@tanstack/react-query";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import { useEffect, useState } from "react";

export function FetchProgress() {
  const busy = useIsFetching() + useIsMutating() > 0;
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    if (!busy) {
      setVisible(false);
      return;
    }
    const timer = setTimeout(() => setVisible(true), 180);
    return () => clearTimeout(timer);
  }, [busy]);

  return (
    <AnimatePresence>
      {visible ? (
        <m.div
          aria-hidden
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0, transition: { duration: 0.3 } }}
          className="pointer-events-none absolute inset-x-0 bottom-0 h-px overflow-hidden rtl:-scale-x-100"
        >
          <span className="block h-full w-2/5 motion-safe:animate-progress bg-linear-to-r from-transparent via-fg to-transparent" />
        </m.div>
      ) : null}
    </AnimatePresence>
  );
}
