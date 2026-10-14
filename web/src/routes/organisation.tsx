import { useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { type FormEvent, useState } from "react";
import { api, RequestError, toRequestError } from "../api/client";
import { useMe, useReference } from "../api/queries";
import { FormError, useFieldError } from "../components/states";
import { Button } from "../components/ui/button";
import { Field, Input } from "../components/ui/field";
import { Card, PageHeader, SectionTitle } from "../components/ui/layout";
import { useI18n } from "../i18n";

export const Route = createFileRoute("/organisation")({
  component: OrganisationPage,
});

const weekdays = [1, 2, 3, 4, 5, 6, 7] as const;

function OrganisationPage() {
  const { t } = useI18n();
  const me = useMe();
  const reference = useReference();
  if (me.data && me.data.role !== "admin") {
    return <p className="text-[14px] text-fg-secondary">{t("error.forbidden")}</p>;
  }
  return (
    <div className="flex flex-col gap-8">
      <PageHeader title={t("nav.organisation")} description={t("organisation.subtitle")} />
      <SettingsForm
        name={reference.data?.settings.organisation_name ?? ""}
        prefix={reference.data?.settings.project_code_prefix ?? "PRJ"}
        timezone={reference.data?.settings.timezone ?? "UTC"}
        days={reference.data?.settings.working_days ?? [1, 2, 3, 4, 5]}
      />
      <Units units={reference.data?.units ?? []} />
    </div>
  );
}

function SettingsForm({
  name,
  prefix,
  timezone,
  days,
}: {
  name: string;
  prefix: string;
  timezone: string;
  days: number[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const fieldMessage = useFieldError();
  const [error, setError] = useState<unknown>();
  const [saved, setSaved] = useState(false);
  const fields = error instanceof RequestError ? error.fields : [];

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setSaved(false);
    const form = new FormData(event.currentTarget);
    const working = weekdays.filter((day) => form.get(`day-${day}`) === "on");
    const res = await api.PUT("/settings", {
      body: {
        organisation_name: String(form.get("organisation_name") ?? ""),
        project_code_prefix: String(form.get("project_code_prefix") ?? ""),
        timezone: String(form.get("timezone") ?? ""),
        working_days: working,
      },
    });
    if (res.error) {
      setError(toRequestError(res.error, res.response));
      return;
    }
    setError(undefined);
    setSaved(true);
    await client.invalidateQueries({ queryKey: ["reference"] });
  };

  return (
    <Card className="flex max-w-[640px] flex-col gap-4 p-6">
      <SectionTitle>{t("organisation.settings")}</SectionTitle>
      <form onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <Field
          id="organisation_name"
          label={t("organisation.name")}
          error={
            fields.includes("organisation_name")
              ? fieldMessage(error, "organisation_name")
              : undefined
          }
        >
          <Input
            id="organisation_name"
            name="organisation_name"
            defaultValue={name}
            maxLength={120}
          />
        </Field>
        <Field
          id="project_code_prefix"
          label={t("organisation.prefix")}
          error={
            fields.includes("project_code_prefix")
              ? fieldMessage(error, "project_code_prefix")
              : undefined
          }
        >
          <Input
            id="project_code_prefix"
            name="project_code_prefix"
            defaultValue={prefix}
            required
            minLength={2}
            maxLength={10}
          />
        </Field>
        <Field
          id="timezone"
          label={t("organisation.timezone")}
          error={fields.includes("timezone") ? fieldMessage(error, "timezone") : undefined}
        >
          <Input id="timezone" name="timezone" defaultValue={timezone} required />
        </Field>
        <fieldset className="flex flex-wrap gap-3">
          <legend className="mb-2 text-[14px] font-medium">{t("organisation.days")}</legend>
          {weekdays.map((day) => (
            <label key={day} className="flex items-center gap-2 text-[14px]">
              <input type="checkbox" name={`day-${day}`} defaultChecked={days.includes(day)} />
              {t(`organisation.day.${day}` as const)}
            </label>
          ))}
        </fieldset>
        {error ? <FormError error={error} /> : null}
        {saved ? <p className="text-[13px] text-fg-secondary">{t("organisation.saved")}</p> : null}
        <Button type="submit">{t("team.save")}</Button>
      </form>
    </Card>
  );
}

function Units({
  units,
}: {
  units: { id: string; name: string; phases: { id: string; name: string }[] }[];
}) {
  const { t } = useI18n();
  const client = useQueryClient();
  const [error, setError] = useState<unknown>();

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const phases = String(form.get("phases") ?? "")
      .split(",")
      .map((name) => name.trim())
      .filter(Boolean)
      .map((name) => ({ name }));
    const res = await api.POST("/units", {
      body: { name: String(form.get("name") ?? ""), phases },
    });
    if (res.error) {
      setError(toRequestError(res.error, res.response));
      return;
    }
    setError(undefined);
    event.currentTarget.reset();
    await client.invalidateQueries({ queryKey: ["reference"] });
  };

  return (
    <Card className="flex max-w-[640px] flex-col gap-4 p-6">
      <SectionTitle>{t("organisation.units")}</SectionTitle>
      {units.length === 0 ? (
        <p className="text-[14px] text-fg-secondary">{t("organisation.unitsEmpty")}</p>
      ) : null}
      <ul className="flex flex-col gap-3">
        {units.map((unit) => (
          <li key={unit.id} className="flex flex-col gap-1">
            <span className="font-medium">{unit.name}</span>
            <span className="text-[13px] text-fg-secondary">
              {unit.phases.map((p) => p.name).join(" · ")}
            </span>
          </li>
        ))}
      </ul>
      <form onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <Field id="unit-name" label={t("organisation.unitName")}>
          <Input id="unit-name" name="name" required maxLength={120} />
        </Field>
        <Field
          id="unit-phases"
          label={t("organisation.phases")}
          hint={t("organisation.phasesHint")}
        >
          <Input
            id="unit-phases"
            name="phases"
            required
            placeholder={t("organisation.phasesPlaceholder")}
          />
        </Field>
        {error ? <FormError error={error} /> : null}
        <Button type="submit">{t("organisation.addUnit")}</Button>
      </form>
    </Card>
  );
}
