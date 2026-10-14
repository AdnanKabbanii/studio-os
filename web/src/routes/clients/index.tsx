import { createFileRoute } from "@tanstack/react-router";
import { AnimatePresence } from "motion/react";
import * as m from "motion/react-m";
import type { FormEvent } from "react";
import { RequestError } from "../../api/client";
import { useClients, useCreateClient } from "../../api/queries";
import { EmptyState, ErrorState, FormError, useFieldError } from "../../components/states";
import { useToast } from "../../components/toast";
import { Button } from "../../components/ui/button";
import { Field, Input } from "../../components/ui/field";
import { Highlight, useHover } from "../../components/ui/highlight";
import { Card, Loading, PageHeader, SectionTitle, Skeleton } from "../../components/ui/layout";
import { useI18n } from "../../i18n";
import { ease, spring, stagger } from "../../lib/motion";

export const Route = createFileRoute("/clients/")({
  component: ClientsPage,
});

function ClientsPage() {
  const { t, formatDateTime } = useI18n();
  const clients = useClients();
  const create = useCreateClient();
  const fieldMessage = useFieldError();
  const toast = useToast();
  const hover = useHover<string>();
  const fields = create.error instanceof RequestError ? create.error.fields : [];

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const formElement = event.currentTarget;
    const form = new FormData(formElement);
    const optional = (name: string) => {
      const v = String(form.get(name) ?? "").trim();
      return v ? { [name]: v } : {};
    };
    create.mutate(
      {
        name: String(form.get("name") ?? ""),
        ...optional("name_ar"),
        ...optional("industry"),
        ...optional("website"),
      },
      {
        onSuccess: (client) => {
          formElement.reset();
          toast({ title: t("toast.clientAdded"), detail: client.name });
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-8">
      <PageHeader title={t("clients.title")} description={t("clients.subtitle")} />

      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_340px]">
        {clients.isError ? (
          <ErrorState error={clients.error} onRetry={() => clients.refetch()} />
        ) : (
          <Card className="overflow-hidden">
            {clients.isPending ? (
              <Loading className="gap-3 p-4">
                <Skeleton className="h-4 w-48" />
                <Skeleton className="h-4 w-36" />
              </Loading>
            ) : clients.data.length === 0 ? (
              <EmptyState title={t("clients.empty.title")} body={t("clients.empty.body")} />
            ) : (
              <ul aria-label={t("clients.list")} onPointerLeave={hover.clear} className="py-1">
                <AnimatePresence initial={false}>
                  {clients.data.map((c, i) => (
                    <m.li
                      key={c.id}
                      layout="position"
                      initial={{ opacity: 0, y: -6, height: 0 }}
                      animate={{
                        opacity: 1,
                        y: 0,
                        height: "auto",
                        transition: { duration: 0.32, ease, delay: stagger(i, 0.02, 4) },
                      }}
                      transition={spring}
                      {...hover.target(c.id)}
                      className="relative isolate grid grid-cols-1 gap-1 px-4 py-3 shadow-divider last:shadow-none sm:grid-cols-[minmax(0,1fr)_160px_120px] sm:items-center sm:gap-4"
                    >
                      <AnimatePresence>
                        {hover.hovered === c.id ? (
                          <Highlight layoutId="client-row" className="inset-x-1.5 inset-y-0.5" />
                        ) : null}
                      </AnimatePresence>
                      <span className="flex min-w-0 flex-col">
                        <span className="truncate font-medium">{c.name}</span>
                        {c.name_ar ? (
                          <span
                            lang="ar"
                            dir="rtl"
                            className="max-w-full self-start truncate text-[13px] text-fg-secondary"
                          >
                            {c.name_ar}
                          </span>
                        ) : null}
                      </span>
                      <span className="truncate text-fg-secondary">{c.industry ?? ""}</span>
                      <span className="text-[13px] text-fg-muted">
                        {formatDateTime(c.created_at)}
                      </span>
                    </m.li>
                  ))}
                </AnimatePresence>
              </ul>
            )}
          </Card>
        )}

        <Card className="p-6">
          <form onSubmit={submit} noValidate className="flex flex-col gap-5">
            <SectionTitle>{t("clients.add")}</SectionTitle>
            <Field
              id="name"
              label={t("clients.name")}
              error={fields.includes("name") ? fieldMessage(create.error, "name") : undefined}
            >
              <Input
                id="name"
                name="name"
                required
                maxLength={200}
                autoComplete="organization"
                aria-invalid={fields.includes("name") || undefined}
              />
            </Field>
            <Field id="name_ar" label={t("clients.nameAr")} hint={t("common.optional")}>
              <Input id="name_ar" name="name_ar" lang="ar" dir="rtl" maxLength={200} />
            </Field>
            <Field id="industry" label={t("clients.industry")} hint={t("common.optional")}>
              <Input id="industry" name="industry" maxLength={120} />
            </Field>
            <Field
              id="website"
              label={t("clients.website")}
              hint={t("common.optional")}
              error={fields.includes("website") ? fieldMessage(create.error, "website") : undefined}
            >
              <Input
                id="website"
                name="website"
                type="url"
                dir="ltr"
                placeholder="https://"
                maxLength={300}
                aria-invalid={fields.includes("website") || undefined}
              />
            </Field>
            {create.isError && fields.length === 0 ? <FormError error={create.error} /> : null}
            <Button
              type="submit"
              variant="primary"
              disabled={create.isPending}
              pending={create.isPending}
            >
              {create.isPending ? t("clients.adding") : t("clients.add")}
            </Button>
          </form>
        </Card>
      </div>
    </div>
  );
}
