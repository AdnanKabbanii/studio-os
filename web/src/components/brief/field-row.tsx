import { FileText, MoreHorizontal } from "lucide-react";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import { type FormEvent, useId, useState } from "react";
import {
  type BriefCheck,
  type BriefItem,
  type BriefItemStatus,
  briefItemStatuses,
  evidenceURL,
  useReviewBriefField,
} from "../../api/brief";
import { useI18n } from "../../i18n";
import { ease } from "../../lib/motion";
import { FormError } from "../states";
import { Button } from "../ui/button";
import { Menu } from "../ui/menu";
import { StatusLabel } from "./score";

const quotesShown = 2;

function useLabel() {
  const { locale } = useI18n();
  return (text: { en: string; ar: string }) => (locale === "ar" ? text.ar : text.en);
}

function needsNote(item: BriefItem, status: BriefItemStatus) {
  return status === "not_applicable" || (status === "present" && item.evidence.length === 0);
}

export function FieldRow({ item, check }: { item: BriefItem; check: BriefCheck }) {
  const { t, locale, formatDateTime } = useI18n();
  const label = useLabel();
  const [reviewing, setReviewing] = useState<BriefItemStatus>();
  const [allQuotes, setAllQuotes] = useState(false);
  const name = label(item.label);
  const question = locale === "ar" ? item.question_ar : item.question_en;
  const quotes = allQuotes ? item.evidence : item.evidence.slice(0, quotesShown);
  const others = (Object.keys(briefItemStatuses) as BriefItemStatus[]).filter(
    (s) => s !== item.status,
  );

  return (
    <li className="flex flex-col gap-2 px-4 py-4 shadow-divider last:shadow-none sm:px-6">
      <div className="flex items-start gap-3">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <h3 className="text-[14px] font-medium">{name}</h3>
            <StatusLabel status={item.status} />
          </div>
          {item.value ? (
            <p className="text-[14px] text-fg" dir="auto">
              {item.value}
            </p>
          ) : null}
        </div>
        <Menu
          label={t("brief.review.menu", { field: name })}
          trigger={<MoreHorizontal aria-hidden className="size-4" />}
          triggerClassName="size-8"
          items={others.map((s) => ({
            label: t(`brief.mark.${s}` as const),
            onSelect: () => setReviewing(s),
          }))}
        />
      </div>

      {quotes.length > 0 ? (
        <ul className="flex flex-col gap-1.5">
          {quotes.map((ev) => {
            const doc = check.documents.find((d) => d.number === ev.document);
            const url = evidenceURL(ev, check.documents);
            const where = [
              ev.document === 1 ? t("brief.projectRecord") : (doc?.title ?? ""),
              doc?.text_unit && doc.text_unit !== "page"
                ? t(`chat.source.${doc.text_unit}` as const, { n: ev.page })
                : t("brief.page", { n: ev.page }),
            ].join(" · ");
            return (
              <li
                key={`${ev.document}-${ev.page}-${ev.quote}`}
                className="relative flex flex-col gap-0.5 ps-3 text-[13px] before:absolute before:inset-y-0.5 before:start-0 before:w-0.5 before:rounded-full before:bg-rail"
              >
                <q className="text-fg-secondary" dir="auto">
                  {ev.quote}
                </q>
                {url ? (
                  <a
                    href={url}
                    target="_blank"
                    rel="noopener"
                    className="inline-flex items-center gap-1 self-start text-[12px] text-fg-muted outline-none hover:text-accent focus-visible:shadow-focus"
                  >
                    <FileText aria-hidden className="size-3" />
                    {where}
                  </a>
                ) : (
                  <span className="text-[12px] text-fg-muted">{where}</span>
                )}
              </li>
            );
          })}
          {item.evidence.length > quotesShown ? (
            <li>
              <button
                type="button"
                onClick={() => setAllQuotes((v) => !v)}
                className="text-[12px] text-fg-muted outline-none hover:text-fg focus-visible:shadow-focus"
              >
                {allQuotes
                  ? t("brief.evidence.less")
                  : t("brief.evidence.more", { count: item.evidence.length - quotesShown })}
              </button>
            </li>
          ) : null}
        </ul>
      ) : null}

      {item.note ? (
        <p className="text-[13px] text-fg-secondary" dir="auto">
          {item.note}
        </p>
      ) : null}

      {question && (item.status === "missing" || item.status === "unclear") ? (
        <p className="flex flex-col gap-0.5 rounded-lg bg-recessed px-3 py-2 text-[13px]">
          <span className="text-[12px] text-fg-muted">{t(`brief.asks.${item.asks}` as const)}</span>
          <span dir="auto">{question}</span>
        </p>
      ) : null}

      {item.review ? (
        <p className="text-[12px] text-fg-muted">
          {t("brief.review.by", {
            name: item.review.by_name,
            status: t(`brief.status.${item.review.status}` as const),
          })}
          {" · "}
          {formatDateTime(item.review.at)}
          {" · "}
          {t("brief.review.found", { status: t(`brief.status.${item.found}` as const) })}
          {item.review.note ? (
            <span className="mt-0.5 block text-fg-secondary" dir="auto">
              {item.review.note}
            </span>
          ) : null}
        </p>
      ) : null}

      <AnimatePresence initial={false}>
        {reviewing ? (
          <m.div
            key="review"
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.22, ease }}
            className="overflow-hidden"
          >
            <ReviewForm
              item={item}
              check={check}
              status={reviewing}
              onDone={() => setReviewing(undefined)}
            />
          </m.div>
        ) : null}
      </AnimatePresence>
    </li>
  );
}

function ReviewForm({
  item,
  check,
  status,
  onDone,
}: {
  item: BriefItem;
  check: BriefCheck;
  status: BriefItemStatus;
  onDone: () => void;
}) {
  const { t } = useI18n();
  const label = useLabel();
  const review = useReviewBriefField(check);
  const id = useId();
  const required = needsNote(item, status);

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const note = String(new FormData(e.currentTarget).get("note") ?? "").trim();
    review.mutate({ key: item.key, status, note }, { onSuccess: onDone });
  };

  return (
    <form onSubmit={submit} className="mt-1 flex flex-col gap-2 rounded-lg bg-recessed p-3">
      <p className="text-[13px] font-medium">
        {t("brief.review.as", {
          field: label(item.label),
          status: t(`brief.status.${status}` as const),
        })}
      </p>
      <label htmlFor={id} className="text-[12px] text-fg-secondary">
        {t("brief.review.note")}{" "}
        <span className="text-fg-muted">
          ({required ? t("brief.review.required") : t("common.optional")})
        </span>
      </label>
      <textarea
        id={id}
        name="note"
        rows={2}
        maxLength={1000}
        required={required}
        dir="auto"
        // biome-ignore lint/a11y/noAutofocus: the form opens because the person chose to review this field
        autoFocus
        className="w-full resize-y rounded-md bg-surface px-3 py-2 text-[14px] text-fg shadow-border outline-none placeholder:text-fg-muted focus-visible:shadow-focus"
      />
      {review.isError ? <FormError error={review.error} /> : null}
      <div className="flex gap-2">
        <Button type="submit" variant="primary" size="sm" pending={review.isPending}>
          {t("brief.review.save")}
        </Button>
        <Button size="sm" variant="ghost" onClick={onDone}>
          {t("common.cancel")}
        </Button>
      </div>
    </form>
  );
}
