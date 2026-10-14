import { FileText } from "lucide-react";
import { type FormEvent, useId, useState } from "react";
import { type BriefCheck, useBriefTemplates, useStartBriefCheck } from "../../api/brief";
import { useDocuments } from "../../api/queries";
import { useI18n } from "../../i18n";
import { cn } from "../../lib/cn";
import { FormError } from "../states";
import { Button } from "../ui/button";
import { Card, Loading, SectionTitle, Skeleton } from "../ui/layout";

export function StartCheckForm({
  code,
  onStarted,
  onCancel,
}: {
  code: string;
  onStarted: (check: BriefCheck) => void;
  onCancel?: (() => void) | undefined;
}) {
  const { t } = useI18n();
  const templates = useBriefTemplates();
  const docs = useDocuments({ project: code });
  const start = useStartBriefCheck(code);
  const pasteId = useId();
  const [picked, setPicked] = useState<Set<string>>();
  const readable = (docs.data ?? []).filter((d) => d.text_status === "extracted");
  // Until someone ticks a box, the project's readable briefs are chosen.
  const chosen = picked ?? new Set(readable.filter((d) => d.kind === "brief").map((d) => d.id));

  const toggle = (id: string) => {
    const next = new Set(chosen);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setPicked(next);
  };

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const text = String(form.get("text") ?? "").trim();
    const templateId = String(form.get("template_id") ?? "");
    if (!templateId) return;
    start.mutate(
      { template_id: templateId, document_ids: [...chosen], ...(text ? { text } : {}) },
      { onSuccess: onStarted },
    );
  };

  return (
    <Card className="p-6">
      <form onSubmit={submit} className="flex flex-col gap-6">
        <div className="flex flex-col gap-1">
          <SectionTitle>{t("brief.form.title")}</SectionTitle>
          <p className="text-[14px] text-fg-secondary">{t("brief.form.templateLabel")}</p>
        </div>
        <label className="flex flex-col gap-1.5 text-[14px]">
          <span className="font-medium">{t("brief.form.templateLabel")}</span>
          <select
            name="template_id"
            required
            className="h-10 rounded-md bg-surface px-3 shadow-border outline-none focus-visible:shadow-focus"
            defaultValue={templates.data?.[0]?.id ?? ""}
          >
            {(templates.data ?? []).map((tpl) => (
              <option key={tpl.id} value={tpl.id}>
                {tpl.name}
              </option>
            ))}
          </select>
          {(templates.data ?? []).length === 0 ? (
            <span className="text-[13px] text-fg-secondary">{t("brief.template.none")}</span>
          ) : null}
        </label>

        <fieldset className="flex flex-col gap-2">
          <legend className="mb-2 text-[14px] font-medium">{t("brief.form.documents")}</legend>
          {docs.isPending ? (
            <Loading className="gap-2">
              <Skeleton className="h-10 w-full" />
            </Loading>
          ) : (docs.data ?? []).length === 0 ? (
            <p className="text-[13px] text-fg-secondary">{t("brief.form.noDocuments")}</p>
          ) : (
            <ul className="flex flex-col gap-1">
              {(docs.data ?? []).map((d) => {
                const ok = d.text_status === "extracted";
                return (
                  <li key={d.id}>
                    <label
                      className={cn(
                        "flex items-center gap-3 rounded-lg px-3 py-2.5 shadow-border has-[:focus-visible]:shadow-focus",
                        ok ? "cursor-pointer hover:bg-hover" : "cursor-not-allowed opacity-60",
                      )}
                    >
                      <input
                        type="checkbox"
                        checked={chosen.has(d.id)}
                        disabled={!ok}
                        onChange={() => toggle(d.id)}
                        className="size-4 shrink-0 accent-[var(--fg)]"
                      />
                      <FileText aria-hidden className="size-4 shrink-0 text-fg-muted" />
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className="truncate text-[14px]" dir="auto">
                          {d.title}
                        </span>
                        <span className="truncate text-[12px] text-fg-muted">
                          <bdi>{d.filename}</bdi>
                          {" · "}
                          {ok ? t(`documents.kind.${d.kind}` as const) : t("brief.form.unreadable")}
                        </span>
                      </span>
                    </label>
                  </li>
                );
              })}
            </ul>
          )}
        </fieldset>

        <div className="flex flex-col gap-2">
          <label htmlFor={pasteId} className="text-[14px] font-medium">
            {t("brief.form.paste")}{" "}
            <span className="font-normal text-fg-muted">({t("brief.form.pasteHint")})</span>
          </label>
          <textarea
            id={pasteId}
            name="text"
            rows={6}
            maxLength={100_000}
            dir="auto"
            className="w-full resize-y rounded-md bg-surface px-3 py-2 text-[14px] leading-6 text-fg shadow-border outline-none placeholder:text-fg-muted hover:shadow-[0_0_0_1px_var(--fg-muted)] focus-visible:shadow-focus"
          />
        </div>

        {start.isError ? <FormError error={start.error} /> : null}

        <div className="flex flex-wrap items-center gap-3">
          <Button type="submit" variant="primary" pending={start.isPending}>
            {t("brief.form.submit")}
          </Button>
          {onCancel ? (
            <Button variant="ghost" onClick={onCancel}>
              {t("common.cancel")}
            </Button>
          ) : null}
          <p className="text-[12px] text-fg-muted">{t("brief.form.note")}</p>
        </div>
      </form>
    </Card>
  );
}
