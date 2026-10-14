import { Copy } from "lucide-react";
import { useState } from "react";
import type { BriefCheck, BriefItem } from "../../api/brief";
import { type Locale, useI18n } from "../../i18n";
import { ar } from "../../i18n/ar";
import { en } from "../../i18n/en";
import { cn } from "../../lib/cn";
import { useToast } from "../toast";
import { Button } from "../ui/button";
import { Card, SectionTitle } from "../ui/layout";

const dictionaries = { en, ar } as const;

const open = (i: BriefItem) => i.status === "missing" || i.status === "unclear";
const question = (i: BriefItem, lang: Locale) => (lang === "ar" ? i.question_ar : i.question_en);

// The email is assembled from the stored questions, not written by the model, so what is copied is
// exactly what was shown and reviewed.
export function followUpEmail(items: BriefItem[], lang: Locale) {
  const d = dictionaries[lang];
  const lines = items.map((i, n) => `${n + 1}. ${question(i, lang)}`);
  return [
    d["brief.email.greeting"],
    "",
    d["brief.email.intro"],
    "",
    ...lines,
    "",
    d["brief.email.closing"],
    d["brief.email.signature"],
  ].join("\n");
}

export function FollowUp({ check }: { check: BriefCheck }) {
  const { t, locale } = useI18n();
  const toast = useToast();
  const [lang, setLang] = useState<Locale>(locale);
  const client = check.items.filter((i) => open(i) && i.asks === "client");
  const team = check.items.filter((i) => open(i) && i.asks === "internal");

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(followUpEmail(client, lang));
      toast({ title: t("brief.followup.copied") });
    } catch {
      toast({ title: t("error.internal") });
    }
  };

  return (
    <Card className="flex flex-col gap-5 p-6">
      <SectionTitle>{t("brief.followup.title")}</SectionTitle>

      <section className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-3">
          <h3 className="text-[14px] font-medium">
            {t("brief.followup.client")}{" "}
            <span className="text-fg-muted tabular-nums">{client.length}</span>
          </h3>
          <fieldset className="flex rounded-md bg-recessed p-0.5">
            <legend className="sr-only">{t("brief.followup.language")}</legend>
            {(["en", "ar"] as const).map((l) => (
              <label
                key={l}
                className={cn(
                  "cursor-pointer rounded-[5px] px-2 py-1 text-[12px] text-fg-secondary has-[:focus-visible]:shadow-focus",
                  lang === l && "bg-surface text-fg shadow-border",
                )}
              >
                <input
                  type="radio"
                  name={`email-lang-${check.id}`}
                  value={l}
                  checked={lang === l}
                  onChange={() => setLang(l)}
                  className="sr-only"
                />
                {t(`language.${l}` as const)}
              </label>
            ))}
          </fieldset>
        </div>
        {client.length === 0 ? (
          <p className="text-[13px] text-fg-secondary">{t("brief.followup.none")}</p>
        ) : (
          <>
            <ol
              lang={lang}
              dir={lang === "ar" ? "rtl" : "ltr"}
              className="flex list-decimal flex-col gap-1.5 ps-5 text-[13px] leading-5 marker:text-fg-muted"
            >
              {client.map((i) => (
                <li key={i.key}>{question(i, lang)}</li>
              ))}
            </ol>
            <Button size="sm" onClick={copy} className="self-start">
              <Copy aria-hidden />
              {t("brief.followup.copy")}
            </Button>
            <p className="text-[12px] text-fg-muted">{t("brief.followup.draft")}</p>
          </>
        )}
      </section>

      {team.length > 0 ? (
        <section className="flex flex-col gap-3 shadow-[inset_0_1px_0_var(--line-soft)] pt-4">
          <h3 className="text-[14px] font-medium">
            {t("brief.followup.team")}{" "}
            <span className="text-fg-muted tabular-nums">{team.length}</span>
          </h3>
          <ul className="flex list-disc flex-col gap-1.5 ps-5 text-[13px] leading-5 marker:text-fg-muted">
            {team.map((i) => (
              <li key={i.key} dir="auto">
                {question(i, locale)}
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </Card>
  );
}
