import { createFileRoute } from "@tanstack/react-router";
import { type FormEvent, useState } from "react";
import { type Department, type DepartmentBody, type Person, RequestError } from "../api/client";
import {
  useArchiveDepartment,
  useCreateDepartment,
  useDepartments,
  useMe,
  useReference,
  useSaveDepartment,
  useSetDefaultSpendingCap,
  useSetUserDepartment,
  useSetUserSpendingCap,
  useSpendingCaps,
  useUsers,
} from "../api/queries";
import { EmptyState, ErrorState, FormError, useFieldError } from "../components/states";
import { useToast } from "../components/toast";
import { Button } from "../components/ui/button";
import { Field, Input, Select } from "../components/ui/field";
import { Card, Loading, PageHeader, SectionTitle, Skeleton } from "../components/ui/layout";
import { Badge, StatusDot } from "../components/ui/status";
import { useI18n } from "../i18n";
import { cn } from "../lib/cn";
import { localName } from "../lib/names";

export const Route = createFileRoute("/team")({
  component: TeamPage,
});

const th = "px-4 py-2.5 text-start text-[12px] font-normal text-fg-secondary";
const td = "px-4 py-3 align-middle";

function TeamPage() {
  const { t } = useI18n();
  const me = useMe();
  const isAdmin = me.data?.role === "admin";
  const departments = useDepartments();
  const users = useUsers();

  return (
    <div className="flex flex-col gap-8">
      <PageHeader title={t("team.title")} description={t("team.subtitle")} />

      <div
        className={cn(
          "grid grid-cols-1 items-start gap-6",
          isAdmin && "lg:grid-cols-[minmax(0,1fr)_340px]",
        )}
      >
        {departments.isError ? (
          <ErrorState error={departments.error} onRetry={() => departments.refetch()} />
        ) : (
          <Card className="overflow-hidden">
            <div className="px-4 pt-5 pb-3">
              <SectionTitle>{t("team.departments")}</SectionTitle>
            </div>
            {departments.isPending ? (
              <Loading className="gap-3 px-4 pb-5">
                <Skeleton className="h-4 w-56" />
                <Skeleton className="h-4 w-40" />
              </Loading>
            ) : departments.data.length === 0 ? (
              <EmptyState title={t("team.departments.empty")} />
            ) : (
              <ul aria-label={t("team.departments")}>
                {departments.data.map((d) => (
                  <DepartmentRow
                    key={d.id}
                    department={d}
                    people={users.data ?? []}
                    isAdmin={isAdmin}
                  />
                ))}
              </ul>
            )}
          </Card>
        )}
        {isAdmin ? <NewDepartment /> : null}
      </div>

      <People people={users} departments={departments.data ?? []} isAdmin={isAdmin} />
      {isAdmin ? <SpendingLimits /> : null}
    </div>
  );
}

function departmentBody(form: FormData): DepartmentBody {
  const nameAr = String(form.get("name_ar") ?? "").trim();
  const unit = String(form.get("unit_id") ?? "");
  return {
    name: String(form.get("name") ?? ""),
    ...(nameAr ? { name_ar: nameAr } : {}),
    ...(unit ? { unit_id: unit } : {}),
  };
}

function UnitChoice({ name, value }: { name: string; value: string | undefined }) {
  const { t } = useI18n();
  const reference = useReference();
  const units = reference.data?.units ?? [];
  return (
    <label className="flex flex-col gap-1.5 text-[14px]">
      <span className="font-medium">{t("team.form.entity")}</span>
      <select
        name={name}
        defaultValue={value ?? ""}
        className="h-10 rounded-md bg-surface px-3 shadow-border outline-none focus-visible:shadow-focus"
      >
        <option value="">{t("team.unit.none")}</option>
        {units.map((unit) => (
          <option key={unit.id} value={unit.id}>
            {unit.name}
          </option>
        ))}
      </select>
    </label>
  );
}

function DepartmentRow({
  department: d,
  people,
  isAdmin,
}: {
  department: Department;
  people: Person[];
  isAdmin: boolean;
}) {
  const { t, locale, formatList } = useI18n();
  const units = useReference().data?.units ?? [];
  const unitName = units.find((u) => u.id === d.unit_id)?.name ?? t("team.unit.none");
  const [editing, setEditing] = useState(false);
  const heads = formatList(d.heads.map((h) => h.display_name));
  const arabicFirst = locale === "ar" && Boolean(d.name_ar);
  const secondary = arabicFirst ? d.name : d.name_ar;

  return (
    <li className="shadow-divider last:shadow-none">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
        <span className="flex min-w-0 flex-1 basis-48 flex-col">
          <span lang={arabicFirst ? "ar" : "en"} className="truncate font-medium">
            {localName(d, locale)}
          </span>
          {secondary ? (
            <span
              lang={arabicFirst ? "en" : "ar"}
              dir={arabicFirst ? "ltr" : "rtl"}
              className="max-w-full self-start truncate text-[13px] text-fg-secondary"
            >
              {secondary}
            </span>
          ) : null}
        </span>
        <Badge>{unitName}</Badge>
        <span className="text-[13px] text-fg-secondary">
          {d.heads.length > 0 ? t("team.ledBy", { names: heads }) : t("team.noHead")}
        </span>
        <span className="text-[13px] text-fg-muted tabular-nums">
          {t("team.members", { n: d.member_count })}
        </span>
        {isAdmin ? (
          <Button
            size="sm"
            variant="ghost"
            aria-expanded={editing}
            onClick={() => setEditing((v) => !v)}
          >
            {t("team.edit")}
          </Button>
        ) : null}
      </div>
      {editing ? (
        <DepartmentEditor department={d} people={people} onDone={() => setEditing(false)} />
      ) : null}
    </li>
  );
}

function DepartmentEditor({
  department: d,
  people,
  onDone,
}: {
  department: Department;
  people: Person[];
  onDone: () => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const save = useSaveDepartment();
  const archive = useArchiveDepartment();
  const fieldMessage = useFieldError();
  const [confirming, setConfirming] = useState(false);
  const eligible = people.filter((p) => p.active && (p.role === "lead" || p.role === "admin"));
  const currentHeads = new Set(d.heads.map((h) => h.user_id));
  const error = save.error ?? archive.error;
  const fields = error instanceof RequestError ? error.fields : [];
  const fieldError = (name: string) =>
    fields.includes(name) ? fieldMessage(error, name) : undefined;
  const idPrefix = `dept-${d.id}`;

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const heads = form.getAll("heads").map(String);
    save.mutate(
      { id: d.id, body: departmentBody(form), heads },
      {
        onSuccess: (saved) => {
          toast({ title: t("toast.departmentSaved"), detail: saved.name });
          onDone();
        },
      },
    );
  };

  const archiveNow = () => {
    if (!confirming) {
      setConfirming(true);
      return;
    }
    archive.mutate(d.id, {
      onSuccess: () => toast({ title: t("toast.departmentArchived"), detail: d.name }),
    });
  };

  return (
    <form
      onSubmit={submit}
      noValidate
      className="flex flex-col gap-5 bg-background px-4 pt-4 pb-5 shadow-divider"
    >
      <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
        <Field id={`${idPrefix}-name`} label={t("team.form.name")} error={fieldError("name")}>
          <Input
            id={`${idPrefix}-name`}
            name="name"
            required
            maxLength={120}
            defaultValue={d.name}
            aria-invalid={fields.includes("name") || undefined}
          />
        </Field>
        <Field
          id={`${idPrefix}-name_ar`}
          label={t("team.form.nameAr")}
          hint={t("common.optional")}
          error={fieldError("name_ar")}
        >
          <Input
            id={`${idPrefix}-name_ar`}
            name="name_ar"
            lang="ar"
            dir="rtl"
            maxLength={120}
            defaultValue={d.name_ar ?? ""}
          />
        </Field>
      </div>
      <UnitChoice name="unit_id" value={d.unit_id} />
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-2 text-[14px] font-medium">{t("team.form.heads")}</legend>
        {eligible.length === 0 ? (
          <p className="text-[13px] text-fg-secondary">{t("team.form.headsHint")}</p>
        ) : (
          <div className="flex flex-wrap gap-2">
            {eligible.map((p) => (
              <label
                key={p.id}
                className="flex h-9 cursor-pointer items-center gap-2 rounded-md bg-surface px-3 text-[14px] shadow-border has-checked:shadow-selected has-focus-visible:shadow-focus"
              >
                <input
                  type="checkbox"
                  name="heads"
                  value={p.id}
                  defaultChecked={currentHeads.has(p.id)}
                  className="accent-fg"
                />
                {p.display_name}
              </label>
            ))}
          </div>
        )}
        {fields.includes("heads") ? (
          <p className="text-[13px]">{fieldMessage(error, "heads")}</p>
        ) : null}
      </fieldset>

      {error && fields.length === 0 ? <FormError error={error} /> : null}
      {fields.includes("department") ? <FormError error={error} /> : null}

      <div className="flex flex-wrap items-center gap-3">
        <Button
          variant="ghost"
          size="sm"
          onClick={archiveNow}
          disabled={d.member_count > 0 || archive.isPending}
          pending={archive.isPending}
          title={d.member_count > 0 ? t("team.archiveBlocked") : undefined}
        >
          {confirming ? t("team.archiveConfirm") : t("team.archive")}
        </Button>
        {d.member_count > 0 ? (
          <span className="text-[13px] text-fg-muted">{t("team.archiveBlocked")}</span>
        ) : null}
        <span className="ms-auto flex gap-3">
          <Button size="sm" onClick={onDone}>
            {t("common.cancel")}
          </Button>
          <Button
            type="submit"
            size="sm"
            variant="primary"
            disabled={save.isPending}
            pending={save.isPending}
          >
            {save.isPending ? t("team.saving") : t("team.save")}
          </Button>
        </span>
      </div>
    </form>
  );
}

function NewDepartment() {
  const { t } = useI18n();
  const toast = useToast();
  const create = useCreateDepartment();
  const fieldMessage = useFieldError();
  const fields = create.error instanceof RequestError ? create.error.fields : [];

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const formElement = event.currentTarget;
    create.mutate(departmentBody(new FormData(formElement)), {
      onSuccess: (d) => {
        formElement.reset();
        toast({ title: t("toast.departmentAdded"), detail: d.name });
      },
    });
  };

  return (
    <Card className="p-6">
      <form onSubmit={submit} noValidate className="flex flex-col gap-5">
        <SectionTitle>{t("team.new")}</SectionTitle>
        <Field
          id="new-dept-name"
          label={t("team.form.name")}
          error={fields.includes("name") ? fieldMessage(create.error, "name") : undefined}
        >
          <Input
            id="new-dept-name"
            name="name"
            required
            maxLength={120}
            aria-invalid={fields.includes("name") || undefined}
          />
        </Field>
        <Field id="new-dept-name_ar" label={t("team.form.nameAr")} hint={t("common.optional")}>
          <Input id="new-dept-name_ar" name="name_ar" lang="ar" dir="rtl" maxLength={120} />
        </Field>
        <UnitChoice name="unit_id" value={undefined} />
        {create.isError && fields.length === 0 ? <FormError error={create.error} /> : null}
        <Button
          type="submit"
          variant="primary"
          disabled={create.isPending}
          pending={create.isPending}
        >
          {create.isPending ? t("team.adding") : t("team.add")}
        </Button>
      </form>
    </Card>
  );
}

function People({
  people,
  departments,
  isAdmin,
}: {
  people: ReturnType<typeof useUsers>;
  departments: Department[];
  isAdmin: boolean;
}) {
  const { t, locale } = useI18n();
  const toast = useToast();
  const move = useSetUserDepartment();
  const names = new Map(departments.map((d) => [d.id, localName(d, locale)]));

  if (people.isError) {
    return <ErrorState error={people.error} onRetry={() => people.refetch()} />;
  }

  return (
    <Card className="overflow-hidden">
      <div className="px-4 pt-5 pb-3">
        <SectionTitle>{t("team.people")}</SectionTitle>
      </div>
      {people.isPending ? (
        <Loading className="gap-3 px-4 pb-5">
          <Skeleton className="h-4 w-48" />
        </Loading>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full border-separate border-spacing-0 text-[14px] [&_td]:shadow-divider [&_th]:shadow-divider [&_tr:last-child_td]:shadow-none">
            <thead>
              <tr>
                <th className={th}>{t("team.people.person")}</th>
                <th className={cn(th, "hidden sm:table-cell")}>{t("team.people.role")}</th>
                <th className={th}>{t("team.people.department")}</th>
              </tr>
            </thead>
            <tbody>
              {people.data.map((p) => (
                <tr key={p.id} className={cn(!p.active && "text-fg-muted")}>
                  <td className={td}>
                    <span className="flex flex-col">
                      <span className="flex items-center gap-2 font-medium">
                        {p.display_name}
                        {p.active ? null : <Badge>{t("team.people.inactive")}</Badge>}
                      </span>
                      <bdi dir="ltr" className="self-start text-[13px] text-fg-secondary">
                        {p.email}
                      </bdi>
                    </span>
                  </td>
                  <td className={cn(td, "hidden text-fg-secondary sm:table-cell")}>
                    {t(`role.${p.role}` as const)}
                  </td>
                  <td className={cn(td, "w-56")}>
                    {isAdmin && p.active ? (
                      <Select
                        aria-label={t("team.people.departmentFor", { name: p.display_name })}
                        value={p.department_id ?? ""}
                        disabled={move.isPending}
                        onChange={(e) => {
                          const departmentId = e.target.value || undefined;
                          move.mutate(
                            { userId: p.id, departmentId },
                            {
                              onSuccess: () =>
                                toast({
                                  title: t("toast.personMoved", { name: p.display_name }),
                                  detail: departmentId
                                    ? (names.get(departmentId) ?? "")
                                    : t("team.people.noDepartment"),
                                }),
                            },
                          );
                        }}
                      >
                        <option value="">{t("team.people.noDepartment")}</option>
                        {departments.map((d) => (
                          <option key={d.id} value={d.id}>
                            {localName(d, locale)}
                          </option>
                        ))}
                      </Select>
                    ) : (
                      <span className="text-fg-secondary">
                        {p.department_id
                          ? (names.get(p.department_id) ?? t("team.people.noDepartment"))
                          : t("team.people.noDepartment")}
                      </span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {move.isError ? (
            <div className="px-4 pb-4">
              <FormError error={move.error} />
            </div>
          ) : null}
        </div>
      )}
    </Card>
  );
}

const capInput = "h-8 w-28 font-mono text-[13px]";

function capFrom(e: FormEvent<HTMLFormElement>) {
  e.preventDefault();
  return String(new FormData(e.currentTarget).get("cap") ?? "").trim();
}

function SpendingLimits() {
  const { t, formatUSD } = useI18n();
  const toast = useToast();
  const caps = useSpendingCaps(true);
  const setDefault = useSetDefaultSpendingCap();
  const setPerson = useSetUserSpendingCap();
  const error = setDefault.error ?? setPerson.error;

  if (caps.isError) return <ErrorState error={caps.error} onRetry={() => caps.refetch()} />;
  const data = caps.data;
  const fallback = data?.default_cap_usd;

  return (
    <Card className="overflow-hidden">
      <div className="flex flex-col gap-1 px-4 pt-5 pb-3">
        <SectionTitle>{t("spending.title")}</SectionTitle>
        <p className="text-[13px] text-fg-secondary">{t("spending.subtitle")}</p>
      </div>
      {!data ? (
        <Loading className="gap-3 px-4 pb-5">
          <Skeleton className="h-4 w-48" />
        </Loading>
      ) : (
        <>
          <form
            key={fallback ?? "none"}
            onSubmit={(e) => {
              const cap = capFrom(e);
              setDefault.mutate(cap, {
                onSuccess: () =>
                  toast({
                    title: t("spending.saved"),
                    detail: cap ? formatUSD(cap) : t("spending.noLimit"),
                  }),
              });
            }}
            className="flex flex-wrap items-end gap-3 px-4 pb-4"
          >
            <Field id="default-cap" label={t("spending.default")} hint={t("spending.defaultHint")}>
              <Input
                id="default-cap"
                name="cap"
                inputMode="decimal"
                dir="ltr"
                defaultValue={fallback ?? ""}
                placeholder={t("spending.noLimit")}
                className={cn(capInput, "h-10")}
              />
            </Field>
            <Button type="submit" pending={setDefault.isPending} disabled={setDefault.isPending}>
              {t("spending.save")}
            </Button>
          </form>
          <div className="overflow-x-auto">
            <table className="w-full border-separate border-spacing-0 text-[14px] [&_td]:shadow-divider [&_th]:shadow-divider [&_tr:last-child_td]:shadow-none">
              <thead>
                <tr>
                  <th className={th}>{t("team.people.person")}</th>
                  <th className={th}>{t("spending.thisMonth")}</th>
                  <th className={th}>{t("spending.limit")}</th>
                </tr>
              </thead>
              <tbody>
                {data.people.map((p) => {
                  const limit = p.cap_usd ?? fallback;
                  const reached = limit !== undefined && Number(p.spent_usd) >= Number(limit);
                  return (
                    <tr key={p.user_id}>
                      <td className={cn(td, "font-medium")}>{p.display_name}</td>
                      <td className={cn(td, "text-fg-secondary")}>
                        <span className="flex items-center gap-2 font-mono text-[13px] tabular-nums">
                          {reached ? <StatusDot tone="red" /> : null}
                          {limit
                            ? t("spending.of", {
                                spent: formatUSD(p.spent_usd),
                                cap: formatUSD(limit),
                              })
                            : formatUSD(p.spent_usd)}
                        </span>
                      </td>
                      <td className={cn(td, "w-64")}>
                        <form
                          key={p.cap_usd ?? "default"}
                          onSubmit={(e) => {
                            const cap = capFrom(e);
                            setPerson.mutate(
                              { userId: p.user_id, capUsd: cap },
                              {
                                onSuccess: () =>
                                  toast({
                                    title: t("spending.savedFor", { name: p.display_name }),
                                    detail: cap ? formatUSD(cap) : t("spending.usesDefault"),
                                  }),
                              },
                            );
                          }}
                          className="flex items-center gap-2"
                        >
                          <Input
                            name="cap"
                            inputMode="decimal"
                            dir="ltr"
                            aria-label={t("spending.limitFor", { name: p.display_name })}
                            defaultValue={p.cap_usd ?? ""}
                            placeholder={fallback ? formatUSD(fallback) : t("spending.noLimit")}
                            className={capInput}
                          />
                          <Button
                            type="submit"
                            size="sm"
                            variant="ghost"
                            disabled={setPerson.isPending}
                          >
                            {t("spending.save")}
                          </Button>
                        </form>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {error ? (
            <div className="px-4 pb-4">
              <FormError error={error} />
            </div>
          ) : null}
        </>
      )}
    </Card>
  );
}
