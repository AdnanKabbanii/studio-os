import { X } from "lucide-react";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";
import { useI18n } from "../i18n";
import { ease, spring } from "../lib/motion";
import { StatusDot } from "./ui/status";

type Toast = { id: number; title: string; detail?: ReactNode };
type Push = (toast: Omit<Toast, "id">) => void;

const ToastContext = createContext<Push | null>(null);
const lifetime = 4500;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const nextId = useRef(0);
  const timers = useRef(new Map<number, ReturnType<typeof setTimeout>>());

  const dismiss = useCallback((id: number) => {
    clearTimeout(timers.current.get(id));
    timers.current.delete(id);
    setToasts((all) => all.filter((t) => t.id !== id));
  }, []);

  const push = useCallback<Push>(
    (toast) => {
      nextId.current += 1;
      const id = nextId.current;
      setToasts((all) => [...all.slice(-2), { ...toast, id }]);
      timers.current.set(
        id,
        setTimeout(() => dismiss(id), lifetime),
      );
    },
    [dismiss],
  );

  useEffect(() => {
    const pending = timers.current;
    return () => {
      for (const timer of pending.values()) clearTimeout(timer);
    };
  }, []);

  return (
    <ToastContext value={push}>
      {children}
      <Toaster toasts={toasts} dismiss={dismiss} />
    </ToastContext>
  );
}

function Toaster({ toasts, dismiss }: { toasts: Toast[]; dismiss: (id: number) => void }) {
  const { t } = useI18n();
  return (
    <section
      aria-live="polite"
      aria-label={t("toast.region")}
      className="pointer-events-none fixed end-4 bottom-4 z-50 flex w-[min(360px,calc(100vw-32px))] flex-col gap-2"
    >
      <AnimatePresence initial={false}>
        {toasts.map((toast) => (
          <m.div
            key={toast.id}
            layout
            initial={{ opacity: 0, y: 16, scale: 0.96 }}
            animate={{
              opacity: 1,
              y: 0,
              scale: 1,
              transition: { ...spring, opacity: { duration: 0.2, ease } },
            }}
            exit={{ opacity: 0, scale: 0.96, transition: { duration: 0.16, ease } }}
            className="pointer-events-auto flex items-start gap-3 rounded-xl bg-surface p-4 shadow-border-medium"
          >
            <StatusDot tone="green" className="mt-[5px]" />
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <p className="font-medium">{toast.title}</p>
              {toast.detail ? (
                <div className="text-[13px] text-fg-secondary">{toast.detail}</div>
              ) : null}
            </div>
            <button
              type="button"
              aria-label={t("toast.dismiss")}
              onClick={() => dismiss(toast.id)}
              className="-me-1 -mt-1 flex size-7 cursor-pointer items-center justify-center rounded-md text-fg-muted outline-none transition-colors duration-150 hover:bg-hover hover:text-fg focus-visible:shadow-focus"
            >
              <X aria-hidden className="size-4" />
            </button>
          </m.div>
        ))}
      </AnimatePresence>
    </section>
  );
}

export function useToast(): Push {
  const push = useContext(ToastContext);
  if (!push) throw new Error("useToast must be used inside ToastProvider");
  return push;
}
