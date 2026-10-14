import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { FilePlus2, FileText } from "lucide-react";
import * as m from "motion/react-m";
import {
  type AssistantTemplate,
  useAssistantTemplates,
  useCreateAssistant,
} from "../../api/assistants";
import { useMe } from "../../api/queries";
import {
  AssistantForm,
  type AssistantFormValues,
  blankAssistant,
} from "../../components/assistants/form";
import { EmptyState, ErrorState } from "../../components/states";
import { useToast } from "../../components/toast";
import { buttonVariants } from "../../components/ui/button";
import { Card, Loading, PageHeader, Skeleton } from "../../components/ui/layout";
import { useI18n } from "../../i18n";
import { ease, stagger } from "../../lib/motion";
import { localDescription, localName } from "../../lib/names";

const blank = "blank";

export const Route = createFileRoute("/assistants/new")({
  validateSearch: (search: Record<string, unknown>): { template?: string } =>
    typeof search.template === "string" && /^[a-z_]{1,40}$/.test(search.template)
      ? { template: search.template }
      : {},
  component: NewAssistantPage,
});

function fromTemplate(tpl: AssistantTemplate): AssistantFormValues {
  return {
    ...blankAssistant,
    template: tpl.key,
    name: tpl.name,
    nameAr: tpl.name_ar,
    description: tpl.description,
    descriptionAr: tpl.description_ar,
    instructions: tpl.instructions,
    effort: tpl.effort,
    knowledge: tpl.knowledge,
    starters: tpl.starters,
  };
}

function NewAssistantPage() {
  const { t, locale } = useI18n();
  const { template } = Route.useSearch();
  const navigate = useNavigate();
  const toast = useToast();
  const me = useMe();
  const canManage = me.data?.role === "admin" || me.data?.role === "lead";
  const templates = useAssistantTemplates(canManage);
  const create = useCreateAssistant();

  if (me.isSuccess && !canManage) {
    return (
      <Card>
        <EmptyState
          title={t("assistants.new")}
          body={t("assistants.emptyMember")}
          action={
            <Link to="/assistants" className={buttonVariants({ size: "sm" })}>
              {t("assistants.back")}
            </Link>
          }
        />
      </Card>
    );
  }

  const chosen =
    template === blank ? undefined : templates.data?.find((tpl) => tpl.key === template);
  const ready = template === blank || chosen !== undefined;

  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        eyebrow={
          <Link to="/assistants" className="text-[13px] hover:text-fg">
            {t("assistants.back")}
          </Link>
        }
        title={t("assistants.new")}
        description={t("assistants.drafts")}
      />

      {templates.isError ? (
        <ErrorState error={templates.error} onRetry={() => void templates.refetch()} />
      ) : !ready ? (
        <TemplatePicker templates={templates.data} />
      ) : (
        <div className="flex max-w-[860px] flex-col gap-6">
          <p className="flex flex-wrap items-center gap-2 text-[13px] text-fg-secondary">
            {t("assistants.form.template")}
            <span className="font-medium text-fg">
              {chosen ? localName(chosen, locale) : t("assistants.form.blank")}
            </span>
            <Link to="/assistants/new" className="text-accent underline-offset-2 hover:underline">
              {t("assistants.form.change")}
            </Link>
          </p>
          <AssistantForm
            key={template}
            mode="create"
            values={chosen ? fromTemplate(chosen) : blankAssistant}
            pending={create.isPending}
            error={create.error}
            onSubmit={(body) =>
              create.mutate(body, {
                onSuccess: (a) => {
                  toast({ title: t("assistants.created"), detail: a.name });
                  return navigate({ to: "/assistants/$id", params: { id: a.id } });
                },
              })
            }
            cancel={
              <Link to="/assistants" className={buttonVariants()}>
                {t("common.cancel")}
              </Link>
            }
          />
        </div>
      )}
    </div>
  );
}

function TemplatePicker({ templates }: { templates: AssistantTemplate[] | undefined }) {
  const { t, locale } = useI18n();
  if (!templates) {
    return (
      <Loading className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} className="h-36 rounded-xl" />
        ))}
      </Loading>
    );
  }
  const options = [
    {
      key: blank,
      name: t("assistants.form.blank"),
      description: t("assistants.form.blankHint"),
    },
    ...templates.map((tpl) => ({
      key: tpl.key,
      name: localName(tpl, locale),
      description: localDescription(tpl, locale),
    })),
  ];
  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-[14px] font-medium">{t("assistants.form.template")}</h2>
      <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {options.map((o, i) => (
          <m.li
            key={o.key}
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.28, ease, delay: stagger(i) }}
          >
            <Link
              to="/assistants/new"
              search={{ template: o.key }}
              className="flex h-full flex-col gap-2 rounded-xl bg-surface p-5 shadow-border outline-none hover:bg-hover focus-visible:shadow-focus"
            >
              <span className="flex items-center gap-2 text-[15px] font-medium" dir="auto">
                {o.key === blank ? (
                  <FilePlus2 aria-hidden className="size-4 shrink-0 text-fg-muted" />
                ) : (
                  <FileText aria-hidden className="size-4 shrink-0 text-fg-muted" />
                )}
                {o.name}
              </span>
              <span className="text-[13px] text-fg-secondary" dir="auto">
                {o.description}
              </span>
            </Link>
          </m.li>
        ))}
      </ul>
    </section>
  );
}
