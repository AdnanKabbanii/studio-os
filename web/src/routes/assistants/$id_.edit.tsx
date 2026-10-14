import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { type Assistant, useAssistant, useUpdateAssistant } from "../../api/assistants";
import { useMe } from "../../api/queries";
import { AssistantForm, type AssistantFormValues } from "../../components/assistants/form";
import { EmptyState, ErrorState } from "../../components/states";
import { useToast } from "../../components/toast";
import { buttonVariants } from "../../components/ui/button";
import { Card, Loading, PageHeader, Skeleton } from "../../components/ui/layout";
import { useI18n } from "../../i18n";
import { localName } from "../../lib/names";

export const Route = createFileRoute("/assistants/$id_/edit")({
  component: EditAssistantPage,
});

function valuesOf(a: Assistant): AssistantFormValues {
  return {
    key: a.key,
    name: a.name,
    nameAr: a.name_ar ?? "",
    description: a.description,
    descriptionAr: a.description_ar,
    instructions: a.instructions ?? "",
    effort: a.effort,
    knowledge: a.knowledge,
    documentIds: a.documents.filter((d) => !d.archived).map((d) => d.id),
    starters: a.starters,
    departmentIds: a.department_ids,
  };
}

function EditAssistantPage() {
  const { id } = Route.useParams();
  const { t, locale } = useI18n();
  const navigate = useNavigate();
  const toast = useToast();
  const me = useMe();
  const canManage = me.data?.role === "admin" || me.data?.role === "lead";
  const assistant = useAssistant(id);
  const update = useUpdateAssistant(id);
  const back = (
    <Link to="/assistants/$id" params={{ id }} className={buttonVariants()}>
      {t("common.cancel")}
    </Link>
  );

  if (assistant.isError) {
    return <ErrorState error={assistant.error} onRetry={() => void assistant.refetch()} />;
  }
  if (!assistant.data || !me.data) {
    return (
      <Loading className="gap-6">
        <Skeleton className="h-10 w-72" />
        <Skeleton className="h-96 w-full rounded-xl" />
      </Loading>
    );
  }
  const a = assistant.data;
  if (!canManage || a.archived_at !== undefined || a.instructions === undefined) {
    return (
      <Card>
        <EmptyState
          title={localName(a, locale)}
          body={a.archived_at ? t("error.invalid_assistant") : t("assistants.emptyMember")}
          action={back}
        />
      </Card>
    );
  }

  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        eyebrow={
          <Link to="/assistants/$id" params={{ id }} className="text-[13px] hover:text-fg">
            {localName(a, locale)}
          </Link>
        }
        title={t("assistants.editTitle")}
      />
      <div className="max-w-[860px]">
        <AssistantForm
          key={a.version}
          mode="edit"
          values={valuesOf(a)}
          pending={update.isPending}
          error={update.error}
          onSubmit={(body) =>
            update.mutate(body, {
              onSuccess: (saved) => {
                toast({ title: t("assistants.saved"), detail: saved.name });
                return navigate({ to: "/assistants/$id", params: { id } });
              },
            })
          }
          cancel={back}
        />
      </div>
    </div>
  );
}
