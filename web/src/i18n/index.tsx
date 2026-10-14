import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useLayoutEffect,
  useMemo,
  useState,
} from "react";
import { ar } from "./ar";
import { en, type MessageKey } from "./en";

export type Locale = "en" | "ar";
export type { MessageKey };

const dictionaries: Record<Locale, Record<MessageKey, string>> = { en, ar };
const storageKey = "studioos.locale";

const intlTags: Record<Locale, string> = {
  en: "en-GB",
  ar: "ar-SA-u-ca-gregory-nu-latn",
};

export function isMessageKey(key: string): key is MessageKey {
  return Object.hasOwn(en, key);
}

export function translate(
  locale: Locale,
  key: MessageKey,
  vars?: Record<string, string | number>,
): string {
  const text = dictionaries[locale][key];
  if (!vars) return text;
  return text.replace(/\{(\w+)\}/g, (match, name: string) => String(vars[name] ?? match));
}

function initialLocale(): Locale {
  try {
    const saved = localStorage.getItem(storageKey);
    if (saved === "en" || saved === "ar") return saved;
  } catch {
    return navigator.language.startsWith("ar") ? "ar" : "en";
  }
  return navigator.language.startsWith("ar") ? "ar" : "en";
}

type I18n = {
  locale: Locale;
  dir: "ltr" | "rtl";
  setLocale: (locale: Locale) => void;
  t: (key: MessageKey, vars?: Record<string, string | number>) => string;
  formatDate: (isoDate: string) => string;
  formatDateTime: (iso: string) => string;
  formatNumber: (n: number, fractionDigits?: number) => string;
  formatCompact: (n: number) => string;
  formatUSD: (amount: string) => string;
  formatList: (items: string[]) => string;
  formatBytes: (bytes: number) => string;
};

const I18nContext = createContext<I18n | null>(null);

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(initialLocale);
  const dir = locale === "ar" ? "rtl" : "ltr";

  useLayoutEffect(() => {
    document.documentElement.lang = locale;
    document.documentElement.dir = dir;
  }, [locale, dir]);

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next);
    try {
      localStorage.setItem(storageKey, next);
    } catch {
      return;
    }
  }, []);

  const value = useMemo<I18n>(() => {
    const dateFormat = new Intl.DateTimeFormat(intlTags[locale], {
      day: "numeric",
      month: "short",
      year: "numeric",
      timeZone: "UTC",
    });
    const dateTimeFormat = new Intl.DateTimeFormat(intlTags[locale], {
      day: "numeric",
      month: "short",
      year: "numeric",
      timeZone: "UTC",
    });
    const compact = new Intl.NumberFormat(intlTags[locale], {
      notation: "compact",
      maximumFractionDigits: 1,
    });
    const usd = new Intl.NumberFormat(intlTags[locale], {
      style: "currency",
      currency: "USD",
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    });
    const usdSmall = new Intl.NumberFormat(intlTags[locale], {
      style: "currency",
      currency: "USD",
      minimumFractionDigits: 2,
      maximumFractionDigits: 4,
    });
    return {
      locale,
      dir,
      setLocale,
      t: (key, vars) => translate(locale, key, vars),
      formatDate: (isoDate) => dateFormat.format(new Date(`${isoDate}T00:00:00Z`)),
      formatDateTime: (iso) => dateTimeFormat.format(new Date(iso)),
      formatNumber: (n, fractionDigits = 0) =>
        new Intl.NumberFormat(intlTags[locale], { maximumFractionDigits: fractionDigits }).format(
          n,
        ),
      formatCompact: (n) => compact.format(n),
      formatBytes: (bytes) => {
        const [unit, value] =
          bytes >= 1024 * 1024
            ? (["megabyte", bytes / (1024 * 1024)] as const)
            : (["kilobyte", Math.max(bytes / 1024, 0.1)] as const);
        return new Intl.NumberFormat(intlTags[locale], {
          style: "unit",
          unit,
          maximumFractionDigits: 1,
        }).format(value);
      },
      formatList: (items) =>
        new Intl.ListFormat(intlTags[locale], { type: "conjunction" }).format(items),
      formatUSD: (amount) => {
        const n = Number(amount);
        return (Math.abs(n) > 0 && Math.abs(n) < 1 ? usdSmall : usd).format(n);
      },
    };
  }, [locale, dir, setLocale]);

  return <I18nContext value={value}>{children}</I18nContext>;
}

export function useI18n(): I18n {
  const ctx = useContext(I18nContext);
  if (!ctx) throw new Error("useI18n must be used inside I18nProvider");
  return ctx;
}
