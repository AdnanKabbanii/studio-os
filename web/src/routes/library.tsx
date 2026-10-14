import { createFileRoute } from "@tanstack/react-router";
import { libraryDocumentKinds } from "../api/client";
import { useDocuments, useMe } from "../api/queries";
import { DocumentList, UploadDocument } from "../components/documents";
import { EmptyState, ErrorState } from "../components/states";
import { Card, Loading, PageHeader, SectionTitle, Skeleton } from "../components/ui/layout";
import { useI18n } from "../i18n";
import { cn } from "../lib/cn";

export const Route = createFileRoute("/library")({
  component: LibraryPage,
});

function LibraryPage() {
  const { t } = useI18n();
  const me = useMe();
  const canEdit = me.data?.role === "admin" || me.data?.role === "lead";
  const docs = useDocuments({ library: true });

  return (
    <div className="flex flex-col gap-8">
      <PageHeader title={t("library.title")} description={t("library.subtitle")} />
      <div
        className={cn(
          "grid grid-cols-1 items-start gap-6",
          canEdit && "lg:grid-cols-[minmax(0,1fr)_340px]",
        )}
      >
        {docs.isError ? (
          <ErrorState error={docs.error} onRetry={() => docs.refetch()} />
        ) : (
          <Card className="overflow-hidden">
            {docs.isPending ? (
              <Loading className="gap-3 p-4">
                <Skeleton className="h-4 w-64" />
                <Skeleton className="h-4 w-48" />
              </Loading>
            ) : docs.data.length === 0 ? (
              <EmptyState title={t("library.empty.title")} body={t("library.empty.body")} />
            ) : (
              <DocumentList documents={docs.data} canAddVersions={canEdit} />
            )}
          </Card>
        )}
        {canEdit ? (
          <Card className="flex flex-col gap-5 p-6">
            <SectionTitle>{t("library.add")}</SectionTitle>
            <UploadDocument scope={{ library: true }} kinds={libraryDocumentKinds} />
          </Card>
        ) : null}
      </div>
    </div>
  );
}
