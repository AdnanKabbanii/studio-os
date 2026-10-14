import type { QueryClient } from "@tanstack/react-query";
import {
  createRootRouteWithContext,
  Link,
  Outlet,
  useNavigate,
  useRouterState,
} from "@tanstack/react-router";
import { Menu as MenuIcon, PanelLeftOpen, SquarePen } from "lucide-react";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import { useCallback, useEffect, useState } from "react";
import { FetchProgress } from "../components/fetch-progress";
import { Sidebar, searchInputId } from "../components/shell/sidebar";
import { buttonVariants } from "../components/ui/button";
import { Rail } from "../components/ui/rail";
import { useI18n } from "../i18n";
import { ease } from "../lib/motion";

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: RootLayout,
  notFoundComponent: NotFound,
});

const collapsedKey = "studioos.sidebar";

function readCollapsed() {
  try {
    return localStorage.getItem(collapsedKey) === "collapsed";
  } catch {
    return false;
  }
}

function RootLayout() {
  const { t, dir } = useI18n();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const [collapsed, setCollapsed] = useState(readCollapsed);
  const [drawer, setDrawer] = useState(false);
  const isChat = pathname === "/" || pathname.startsWith("/chat/");

  const collapse = useCallback((next: boolean) => {
    setCollapsed(next);
    try {
      localStorage.setItem(collapsedKey, next ? "collapsed" : "open");
    } catch {
      return;
    }
  }, []);

  useEffect(() => {
    if (pathname) setDrawer(false);
  }, [pathname]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      if (mod && e.shiftKey && e.key.toLowerCase() === "o") {
        e.preventDefault();
        void navigate({ to: "/" });
      } else if (mod && e.key.toLowerCase() === "k") {
        e.preventDefault();
        if (window.matchMedia("(max-width: 767px)").matches) setDrawer(true);
        else collapse(false);
        requestAnimationFrame(() => document.getElementById(searchInputId)?.focus());
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navigate, collapse]);

  const iconButton =
    "flex size-9 items-center justify-center rounded-md text-fg-secondary outline-none hover:bg-hover hover:text-fg focus-visible:shadow-focus";
  return (
    <div className="flex h-dvh overflow-hidden bg-background text-fg">
      <a
        href="#main"
        className="pointer-events-none absolute start-4 top-4 z-50 rounded-md bg-surface px-3 py-2 text-accent opacity-0 outline-none focus-visible:pointer-events-auto focus-visible:opacity-100 focus-visible:shadow-focus"
      >
        {t("app.skip")}
      </a>

      {collapsed ? null : (
        <div className="hidden h-full shrink-0 md:block">
          <Sidebar onCollapse={() => collapse(true)} />
        </div>
      )}

      <AnimatePresence>
        {drawer ? (
          <>
            <m.button
              type="button"
              aria-label={t("nav.closeMenu")}
              initial={{ opacity: 0 }}
              animate={{ opacity: 1 }}
              exit={{ opacity: 0 }}
              onClick={() => setDrawer(false)}
              className="fixed inset-0 z-40 bg-black/40 md:hidden"
            />
            <m.div
              initial={{ x: dir === "rtl" ? "100%" : "-100%" }}
              animate={{ x: 0 }}
              exit={{ x: dir === "rtl" ? "100%" : "-100%" }}
              transition={{ duration: 0.28, ease }}
              className="fixed inset-y-0 start-0 z-50 shadow-[0_0_40px_var(--shade)] md:hidden"
            >
              <Sidebar onClose={() => setDrawer(false)} />
            </m.div>
          </>
        ) : null}
      </AnimatePresence>

      <div className="relative flex min-w-0 flex-1 flex-col">
        <div className="flex h-12 shrink-0 items-center gap-1 px-2 md:hidden">
          <button
            type="button"
            onClick={() => setDrawer(true)}
            aria-label={t("nav.openMenu")}
            className={iconButton}
          >
            <MenuIcon aria-hidden className="size-5" />
          </button>
          <span className="flex-1 text-center text-[15px] font-semibold ltr:tracking-[-0.02em]">
            {t("app.name")}
          </span>
          <Link to="/" aria-label={t("nav.newChat")} className={iconButton}>
            <SquarePen aria-hidden className="size-5" />
          </Link>
        </div>
        {collapsed ? (
          <div className="absolute start-3 top-3 z-30 hidden gap-1 md:flex">
            <button
              type="button"
              onClick={() => collapse(false)}
              aria-label={t("nav.expand")}
              title={t("nav.expand")}
              className={iconButton}
            >
              <PanelLeftOpen aria-hidden className="size-4 rtl:-scale-x-100" />
            </button>
            <Link
              to="/"
              aria-label={t("nav.newChat")}
              title={t("nav.newChat")}
              className={iconButton}
            >
              <SquarePen aria-hidden className="size-4" />
            </Link>
          </div>
        ) : null}
        <div className="relative">
          <FetchProgress />
        </div>
        <main id="main" className="min-h-0 flex-1 overflow-y-auto">
          {isChat ? (
            <Outlet />
          ) : (
            <div className="mx-auto max-w-[1200px] px-4 py-10 sm:px-6">
              <m.div
                key={pathname}
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.32, ease }}
              >
                <Outlet />
              </m.div>
            </div>
          )}
        </main>
      </div>
    </div>
  );
}

function NotFound() {
  const { t } = useI18n();
  return (
    <div className="flex flex-col items-center gap-3 py-24 text-center">
      <Rail count={9} current={-1} className="mb-6 w-48" />
      <h1 className="text-[32px] leading-10 font-semibold ltr:tracking-[-0.04em]">
        {t("notFound.title")}
      </h1>
      <p className="text-fg-secondary">{t("notFound.body")}</p>
      <Link to="/projects" className={buttonVariants({ variant: "primary", className: "mt-4" })}>
        {t("notFound.home")}
      </Link>
    </div>
  );
}
