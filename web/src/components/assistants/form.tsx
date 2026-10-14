import * as m from "motion/react-m";
import { type FormEvent, type ReactNode, useState } from "react";
import {
  type AssistantBody,
  type AssistantEffort,
  type AssistantKnowledge,
  assistantEfforts,
  assistantKnowledge,
} from "../../api/assistants";
import { RequestError } from "../../api/client";
import { useDepartments, useDocuments } from "../../api/queries";
import { type MessageKey, useI18n } from "../../i18n";
import { cn } from "../../lib/cn";
import { spring } from "../../lib/motion";
import { localName } from "../../lib/names";
import { FormError } from "../states";
import { Button } from "../ui/button";
import { Field, Input, Textarea } from "../ui/field";
import { Card, SectionTitle } from "../ui/layout";
import { Code, StatusDot } from "../ui/status";

export type AssistantFormValues = {
  template?: string;
  key: string;
  name: string;
  nameAr: string;
  description: string;
  descriptionAr: string;
  instructions: string;
  effort: AssistantEffort;
  knowledge: AssistantKnowledge;
  documentIds: readonly string[];
  starters: readonly string[];
  departmentIds: readonly string[];
};

export const blankAssistant: AssistantFormValues = {
  key: "",
  name: "",
  nameAr: "",
  description: "",
  descriptionAr: "",
  instructions: "",
  effort: "medium",
  knowledge: "library",
  documentIds: [],
  starters: [],
  departmentIds: [],
};

const fieldMessages: Record<string, MessageKey> = {
  name: "assistants.form.nameError",
  name_ar: "error.invalid_name_ar",
  key: "assistants.form.keyError",
  description: "assistants.form.descriptionError",
  description_ar: "assistants.form.descriptionError",
  instructions: "assistants.form.instructionsError",
  document_ids: "assistants.form.documentsError",
  starters: "assistants.form.startersError",
  department_ids: "assistants.form.departmentsError",
  note: "assistants.form.noteError",
};

const textarea = "min-h-24";

export function AssistantForm({
  mode,
  values,
  onSubmit,
  pending,
  error,
  cancel,
}: {
  mode: "create" | "edit";
  values: AssistantFormValues;
  onSubmit: (body: AssistantBody) => void;
  pending: boolean;
  error: unknown;
  cancel: ReactNode;
}) {
  const { t, locale } = useI18n();
  const departments = useDepartments();
  const library = useDocuments({ library: true });
  const [knowledge, setKnowledge] = useState<AssistantKnowledge>(values.knowledge);

  // Huma reports array items as "starters[2]"; the form shows one message per field.
  const fields =
    error instanceof RequestError ? error.fields.map((f) => f.split(/[.[]/)[0] ?? f) : [];
  const fieldError = (name: string) => {
    const key = fieldMessages[name];
    return key && fields.includes(name) ? t(key) : undefined;
  };
  const unmapped = error !== null && !fields.some((f) => Object.hasOwn(fieldMessages, f));

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const text = (name: string) => String(form.get(name) ?? "").trim();
    const key = text("key");
    const note = text("note");
    onSubmit({
      ...(mode === "create" && values.template ? { template: values.template } : {}),
      ...(mode === "create" && key ? { key } : {}),
      name: text("name"),
      name_ar: text("name_ar"),
      description: text("description"),
      description_ar: text("description_ar"),
      instructions: text("instructions"),
      effort: form.get("effort") as AssistantEffort,
      knowledge,
      ...(knowledge === "selected"
        ? { document_ids: form.getAll("document_ids").map(String) }
        : {}),
      starters: text("starters")
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean),
      department_ids: form.getAll("department_ids").map(String),
      ...(mode === "edit" && note ? { note } : {}),
    });
  };

  const activeDepartments = departments.data ?? [];
  const libraryDocs = library.data ?? [];

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-6">
      <Card className="flex flex-col gap-6 p-6">
        <SectionTitle>{t("assistants.form.details")}</SectionTitle>
        <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
          <Field id="name" label={t("assistants.form.name")} error={fieldError("name")}>
            <Input
              id="name"
              name="name"
              required
              maxLength={80}
              autoComplete="off"
              defaultValue={values.name}
              aria-invalid={fields.includes("name") || undefined}
            />
          </Field>
          <Field
            id="name_ar"
            label={t("assistants.form.nameAr")}
            hint={t("common.optional")}
            error={fieldError("name_ar")}
          >
            <Input
              id="name_ar"
              name="name_ar"
              dir="rtl"
              lang="ar"
              maxLength={80}
              autoComplete="off"
              defaultValue={values.nameAr}
              aria-invalid={fields.includes("name_ar") || undefined}
            />
          </Field>
          <Field
            id="description"
            label={t("assistants.form.description")}
            hint={t("common.optional")}
            error={fieldError("description")}
          >
            <Textarea
              id="description"
              name="description"
              rows={3}
              maxLength={500}
              dir="auto"
              defaultValue={values.description}
              className={textarea}
            />
          </Field>
          <Field
            id="description_ar"
            label={t("assistants.form.descriptionAr")}
            hint={t("common.optional")}
            error={fieldError("description_ar")}
          >
            <Textarea
              id="description_ar"
              name="description_ar"
              rows={3}
              maxLength={500}
              dir="rtl"
              lang="ar"
              defaultValue={values.descriptionAr}
              className={textarea}
            />
          </Field>
        </div>
        {mode === "create" ? (
          <Field
            id="key"
            label={t("assistants.form.key")}
            hint={t("assistants.form.keyHint")}
            error={fieldError("key")}
          >
            <Input
              id="key"
              name="key"
              dir="ltr"
              maxLength={40}
              autoComplete="off"
              spellCheck={false}
              placeholder={t("assistants.form.keyAuto")}
              defaultValue={values.key}
              className="font-mono"
              aria-invalid={fields.includes("key") || undefined}
            />
          </Field>
        ) : (
          <p className="flex items-center gap-2 text-[13px] text-fg-secondary">
            {t("assistants.form.key")}
            <Code className="text-[12px]">{values.key}</Code>
          </p>
        )}
      </Card>

      <Card className="flex flex-col gap-6 p-6">
        <SectionTitle>{t("assistants.form.behaviour")}</SectionTitle>
        <Field
          id="instructions"
          label={t("assistants.form.instructions")}
          hint={t("assistants.form.instructionsHint")}
          error={fieldError("instructions")}
        >
          <Textarea
            id="instructions"
            name="instructions"
            required
            rows={14}
            maxLength={20_000}
            dir="auto"
            defaultValue={values.instructions}
            className="min-h-60 text-[13px]"
            aria-invalid={fields.includes("instructions") || undefined}
          />
        </Field>

        <Choices
          name="knowledge"
          legend={t("assistants.form.knowledge")}
          hint={t("assistants.form.knowledgeHint")}
          options={Object.keys(assistantKnowledge) as AssistantKnowledge[]}
          label={(k) => t(`assistants.knowledge.${k}` as const)}
          chosen={knowledge}
          onChoose={setKnowledge}
        />
        {knowledge === "selected" ? (
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-2 text-[14px] font-medium">
              {t("assistants.form.documents")}
            </legend>
            {library.isSuccess && libraryDocs.length === 0 ? (
              <p className="text-[13px] text-fg-secondary">{t("assistants.form.noLibrary")}</p>
            ) : (
              <ul className="flex max-h-72 flex-col overflow-y-auto rounded-lg shadow-border">
                {libraryDocs.map((d) => (
                  <li key={d.id} className="shadow-divider last:shadow-none">
                    <label className="flex cursor-pointer items-center gap-3 px-3 py-2.5 text-[14px] hover:bg-hover">
                      <input
                        type="checkbox"
                        name="document_ids"
                        value={d.id}
                        defaultChecked={values.documentIds.includes(d.id)}
                        className="size-4 shrink-0 accent-fg"
                      />
                      <span className="min-w-0 flex-1 truncate" dir="auto">
                        {d.title}
                      </span>
                      <span className="shrink-0 text-[12px] text-fg-muted">
                        {t(`documents.kind.${d.kind}` as const)}
                      </span>
                    </label>
                  </li>
                ))}
              </ul>
            )}
            <FieldMessage message={fieldError("document_ids")} />
          </fieldset>
        ) : null}

        <Choices
          name="effort"
          legend={t("assistants.form.effort")}
          hint={t("assistants.form.effortHint")}
          options={Object.keys(assistantEfforts) as AssistantEffort[]}
          label={(e) => t(`assistants.effort.${e}` as const)}
          initial={values.effort}
        />

        <Field
          id="starters"
          label={t("assistants.form.starters")}
          hint={t("assistants.form.startersHint")}
          error={fieldError("starters")}
        >
          <Textarea
            id="starters"
            name="starters"
            rows={4}
            dir="auto"
            defaultValue={values.starters.join("\n")}
            className={textarea}
            aria-invalid={fields.includes("starters") || undefined}
          />
        </Field>
      </Card>

      <Card className="flex flex-col gap-4 p-6">
        <div className="flex flex-col gap-1">
          <SectionTitle>{t("assistants.form.access")}</SectionTitle>
          <p className="text-[13px] text-fg-secondary">{t("assistants.form.departmentsHint")}</p>
        </div>
        <fieldset className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <legend className="sr-only">{t("assistants.form.departments")}</legend>
          {activeDepartments.map((d) => (
            <label
              key={d.id}
              className="flex cursor-pointer items-center gap-3 rounded-lg px-3 py-2.5 text-[14px] shadow-border hover:bg-hover has-focus-visible:shadow-focus"
            >
              <input
                type="checkbox"
                name="department_ids"
                value={d.id}
                defaultChecked={values.departmentIds.includes(d.id)}
                className="size-4 shrink-0 accent-fg"
              />
              {localName(d, locale)}
            </label>
          ))}
        </fieldset>
        <FieldMessage message={fieldError("department_ids")} />
      </Card>

      {mode === "edit" ? (
        <Card className="flex flex-col gap-4 p-6">
          <p className="text-[13px] text-fg-secondary">{t("assistants.form.versioning")}</p>
          <Field
            id="note"
            label={t("assistants.form.note")}
            hint={t("assistants.form.noteHint")}
            error={fieldError("note")}
          >
            <Input id="note" name="note" maxLength={500} autoComplete="off" dir="auto" />
          </Field>
        </Card>
      ) : null}

      {unmapped ? <FormError error={error} /> : null}

      <div className="flex justify-end gap-3">
        {cancel}
        <Button type="submit" variant="primary" disabled={pending} pending={pending}>
          {mode === "create" ? t("assistants.form.create") : t("assistants.form.save")}
        </Button>
      </div>
    </form>
  );
}

function FieldMessage({ message }: { message: string | undefined }) {
  if (!message) return null;
  return (
    <p className="flex items-center gap-2 text-[13px]">
      <StatusDot tone="red" />
      {message}
    </p>
  );
}

function Choices<T extends string>({
  name,
  legend,
  hint,
  options,
  label,
  chosen,
  initial,
  onChoose,
}: {
  name: string;
  legend: string;
  hint: string;
  options: readonly T[];
  label: (option: T) => string;
  chosen?: T;
  initial?: T;
  onChoose?: (option: T) => void;
}) {
  const [own, setOwn] = useState(initial ?? options[0]);
  const current = chosen ?? own;
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-2 text-[14px] font-medium">
        {legend}
        <span className="ms-1.5 font-normal text-fg-muted">({hint})</span>
      </legend>
      <div className={cn("grid grid-cols-1 gap-2", options.length === 3 && "sm:grid-cols-3")}>
        {options.map((option) => (
          <label
            key={option}
            className="relative isolate flex cursor-pointer items-center rounded-lg bg-surface px-3 py-2.5 text-[14px] shadow-border transition-colors duration-150 hover:bg-recessed has-focus-visible:shadow-focus"
          >
            {current === option ? (
              <m.span
                aria-hidden
                layoutId={`${name}-choice`}
                transition={spring}
                className="pointer-events-none absolute inset-0 rounded-lg shadow-selected"
              />
            ) : null}
            <input
              type="radio"
              name={name}
              value={option}
              checked={current === option}
              onChange={() => {
                setOwn(option);
                onChoose?.(option);
              }}
              className="sr-only"
            />
            {label(option)}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
