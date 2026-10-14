import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import * as m from "motion/react-m";
import { type FormEvent, useState } from "react";
import { RequestError } from "../../api/client";
import { useClients, useCreateProject, useReference } from "../../api/queries";
import { FormError, useFieldError } from "../../components/states";
import { useToast } from "../../components/toast";
import { Button, buttonVariants } from "../../components/ui/button";
import { Field, Input, Select } from "../../components/ui/field";
import { Card, PageHeader } from "../../components/ui/layout";
import { Code } from "../../components/ui/status";
import { useI18n } from "../../i18n";
import { spring } from "../../lib/motion";

export const Route = createFileRoute("/projects/new")({
  component: NewProjectPage,
});

function NewProjectPage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const clients = useClients();
  const reference = useReference();
  const create = useCreateProject();
  const fieldMessage = useFieldError();
  const toast = useToast();
  const units = reference.data?.units ?? [];
  const [chosen, setChosen] = useState("");

  const fields = create.error instanceof RequestError ? create.error.fields : [];
  const fieldError = (name: string) =>
    fields.includes(name) ? fieldMessage(create.error, name) : undefined;

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const unitId = String(form.get("unit_id") ?? "");
    if (!unitId) return;
    const clientId = String(form.get("client_id") ?? "");
    const dueOn = String(form.get("due_on") ?? "");
    create.mutate(
      {
        unit_id: unitId,
        title: String(form.get("title") ?? ""),
        ...(clientId ? { client_id: clientId } : {}),
        ...(dueOn ? { due_on: dueOn } : {}),
      },
      {
        onSuccess: (p) => {
          toast({ title: t("toast.projectCreated"), detail: <Code>{p.code}</Code> });
          return navigate({ to: "/projects/$code", params: { code: p.code } });
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-8">
      <PageHeader title={t("newProject.title")} description={t("newProject.subtitle")} />

      <Card className="max-w-[640px] p-6">
        <form onSubmit={submit} noValidate className="flex flex-col gap-6">
          <fieldset
            className="flex flex-col gap-2"
            onChange={(event) => {
              const target = event.target;
              if (target instanceof HTMLInputElement) setChosen(target.value);
            }}
          >
            <legend className="mb-2 text-[14px] font-medium">{t("newProject.unit")}</legend>
            {units.length === 0 ? (
              <p className="text-[14px] text-fg-secondary">{t("newProject.noUnits")}</p>
            ) : null}
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              {units.map((option) => (
                <label
                  key={option.id}
                  className="relative isolate flex cursor-pointer flex-col gap-1 rounded-lg bg-surface p-4 shadow-border transition-colors duration-150 hover:bg-recessed has-focus-visible:shadow-focus"
                >
                  {(chosen || units[0]?.id) === option.id ? (
                    <m.span
                      aria-hidden
                      layoutId="entity-choice"
                      transition={spring}
                      className="pointer-events-none absolute inset-0 rounded-lg shadow-selected"
                    />
                  ) : null}
                  <input
                    type="radio"
                    name="unit_id"
                    value={option.id}
                    defaultChecked={option.id === units[0]?.id}
                    className="sr-only"
                  />
                  <span className="font-medium">{option.name}</span>
                  <span className="text-[13px] text-fg-secondary">
                    {option.phases.map((phase) => phase.name).join(" · ")}
                  </span>
                </label>
              ))}
            </div>
          </fieldset>

          <Field id="title" label={t("newProject.name")} error={fieldError("title")}>
            <Input
              id="title"
              name="title"
              required
              maxLength={200}
              autoComplete="off"
              placeholder={t("newProject.namePlaceholder")}
              aria-invalid={fields.includes("title") || undefined}
            />
          </Field>

          <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
            <Field id="client_id" label={t("newProject.client")} hint={t("common.optional")}>
              <Select id="client_id" name="client_id" defaultValue="">
                <option value="">{t("newProject.noClient")}</option>
                {(clients.data ?? []).map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field
              id="due_on"
              label={t("newProject.due")}
              hint={t("common.optional")}
              error={fieldError("due_on")}
            >
              <Input
                id="due_on"
                name="due_on"
                type="date"
                aria-invalid={fields.includes("due_on") || undefined}
              />
            </Field>
          </div>

          {create.isError && fields.length === 0 ? <FormError error={create.error} /> : null}

          <div className="flex justify-end gap-3">
            <Link to="/projects" className={buttonVariants()}>
              {t("common.cancel")}
            </Link>
            <Button
              type="submit"
              variant="primary"
              disabled={create.isPending}
              pending={create.isPending}
            >
              {create.isPending ? t("newProject.submitting") : t("newProject.submit")}
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}
