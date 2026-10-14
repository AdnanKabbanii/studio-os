import { FileText, Upload } from "lucide-react";
import { type ChangeEvent, type DragEvent, type FormEvent, useId, useRef, useState } from "react";
import { type DocumentKind, type DocumentSummary, RequestError } from "../api/client";
import {
  type DocumentScope,
  useAddDocumentVersion,
  useDocument,
  useUploadDocument,
} from "../api/queries";
import { useI18n } from "../i18n";
import { cn } from "../lib/cn";
import { FormError, useFieldError } from "./states";
import { useToast } from "./toast";
import { Button, buttonVariants } from "./ui/button";
import { Field, Input, Select } from "./ui/field";
import { Loading, Skeleton } from "./ui/layout";
import { Badge } from "./ui/status";

export const maxUploadBytes = 50 * 1024 * 1024;
const accept = ".pdf,.docx,.xlsx,.pptx,.png,.jpg,.jpeg,.webp,.txt,.csv,.dwg,.dxf";
const viewable = new Set(["application/pdf", "image/png", "image/jpeg", "image/webp"]);

const fileURL = (id: string, version: number, inline = false) =>
  `/api/documents/${id}/versions/${version}/file${inline ? "?inline=true" : ""}`;

export function DocumentList({
  documents,
  canAddVersions,
}: {
  documents: DocumentSummary[];
  canAddVersions: boolean;
}) {
  return (
    <ul className="flex flex-col">
      {documents.map((d) => (
        <DocumentRow key={d.id} document={d} canAddVersions={canAddVersions} />
      ))}
    </ul>
  );
}

function DocumentRow({
  document: d,
  canAddVersions,
}: {
  document: DocumentSummary;
  canAddVersions: boolean;
}) {
  const { t, formatDateTime, formatBytes } = useI18n();
  const [history, setHistory] = useState(false);

  return (
    <li className="shadow-divider last:shadow-none">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
        <FileText aria-hidden className="size-5 shrink-0 text-fg-muted" />
        <span className="flex min-w-0 flex-1 basis-56 flex-col">
          <span className="truncate font-medium">{d.title}</span>
          <button
            type="button"
            aria-expanded={history}
            onClick={() => setHistory((v) => !v)}
            className="self-start rounded-sm text-start text-[13px] text-fg-secondary outline-none hover:text-fg focus-visible:shadow-focus"
          >
            {t("documents.versionMeta", {
              version: d.latest_version,
              size: formatBytes(d.size_bytes),
              by: d.latest_by,
              date: formatDateTime(d.latest_at),
            })}
          </button>
        </span>
        <Badge>{t(`documents.kind.${d.kind}` as const)}</Badge>
        <span className="flex items-center gap-1">
          {viewable.has(d.mime_type) ? (
            <a
              href={fileURL(d.id, d.latest_version, true)}
              target="_blank"
              rel="noopener"
              className={buttonVariants({ variant: "ghost", size: "sm" })}
            >
              {t("documents.view")}
            </a>
          ) : null}
          <a
            href={fileURL(d.id, d.latest_version)}
            download
            className={buttonVariants({ variant: "ghost", size: "sm" })}
          >
            {t("documents.download")}
          </a>
          {canAddVersions ? <NewVersionButton documentId={d.id} title={d.title} /> : null}
        </span>
      </div>
      {history ? <VersionHistory documentId={d.id} /> : null}
    </li>
  );
}

function VersionHistory({ documentId }: { documentId: string }) {
  const { t, formatDateTime, formatBytes } = useI18n();
  const doc = useDocument(documentId);
  return (
    <div className="bg-background px-4 py-3 ps-13 shadow-divider">
      <p className="mb-2 text-[12px] text-fg-secondary">{t("documents.history")}</p>
      {doc.isPending ? (
        <Loading>
          <Skeleton className="h-4 w-64" />
        </Loading>
      ) : doc.isError ? (
        <FormError error={doc.error} />
      ) : (
        <ol className="flex flex-col gap-2">
          {doc.data.versions.map((v) => (
            <li key={v.version} className="flex flex-wrap items-center gap-x-3 text-[13px]">
              <span className="font-medium tabular-nums">v{v.version}</span>
              <bdi className="min-w-0 truncate">{v.filename}</bdi>
              <span className="text-fg-secondary">
                {formatBytes(v.size_bytes)} · {v.uploaded_by_name} · {formatDateTime(v.created_at)}
              </span>
              <a
                href={fileURL(documentId, v.version)}
                download
                className="rounded-sm text-accent outline-none hover:underline focus-visible:shadow-focus"
              >
                {t("documents.download")}
              </a>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function NewVersionButton({ documentId, title }: { documentId: string; title: string }) {
  const { t } = useI18n();
  const toast = useToast();
  const input = useRef<HTMLInputElement>(null);
  const add = useAddDocumentVersion();
  const message = useFieldError();
  const [tooLarge, setTooLarge] = useState(false);

  const choose = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    setTooLarge(file.size > maxUploadBytes);
    if (file.size > maxUploadBytes) return;
    add.mutate(
      { documentId, file },
      { onSuccess: () => toast({ title: t("toast.versionUploaded"), detail: title }) },
    );
  };

  return (
    <>
      <input
        ref={input}
        type="file"
        accept={accept}
        className="sr-only"
        tabIndex={-1}
        aria-hidden
        onChange={choose}
      />
      <Button
        size="sm"
        variant="ghost"
        pending={add.isPending}
        disabled={add.isPending}
        onClick={() => input.current?.click()}
      >
        {t("documents.newVersion")}
      </Button>
      {tooLarge || add.isError ? (
        <span role="alert" className="basis-full text-[13px] text-fg">
          {tooLarge ? t("documents.tooLarge") : message(add.error, "file")}
        </span>
      ) : null}
    </>
  );
}

export function UploadDocument({
  scope,
  kinds,
}: {
  scope: DocumentScope;
  kinds: readonly DocumentKind[];
}) {
  const { t, formatBytes } = useI18n();
  const toast = useToast();
  const upload = useUploadDocument();
  const fieldMessage = useFieldError();
  const id = useId();
  const [file, setFile] = useState<File | null>(null);
  const [dragging, setDragging] = useState(false);
  const [localError, setLocalError] = useState<
    "documents.tooLarge" | "documents.chooseFile" | null
  >(null);
  const fields = upload.error instanceof RequestError ? upload.error.fields : [];

  const pick = (next: File | undefined) => {
    if (!next) return;
    setLocalError(next.size > maxUploadBytes ? "documents.tooLarge" : null);
    setFile(next);
  };

  const drop = (event: DragEvent<HTMLLabelElement>) => {
    event.preventDefault();
    setDragging(false);
    pick(event.dataTransfer.files[0]);
  };

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const formElement = event.currentTarget;
    if (!file) {
      setLocalError("documents.chooseFile");
      return;
    }
    if (file.size > maxUploadBytes) return;
    const form = new FormData(formElement);
    const kind = kinds.find((k) => k === form.get("kind"));
    if (!kind) return;
    const title = String(form.get("title") ?? "").trim();
    upload.mutate(
      { scope, file, kind, ...(title ? { title } : {}) },
      {
        onSuccess: (doc) => {
          formElement.reset();
          setFile(null);
          toast({ title: t("toast.documentUploaded"), detail: doc.title });
        },
      },
    );
  };

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-5">
      <label
        htmlFor={`${id}-file`}
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={drop}
        className={cn(
          "flex cursor-pointer flex-col items-center gap-2 rounded-lg bg-background px-4 py-6 text-center shadow-border has-focus-visible:shadow-focus",
          dragging && "bg-hover shadow-selected",
        )}
      >
        <Upload aria-hidden className="size-5 text-fg-muted" />
        {file ? (
          <span className="flex flex-col">
            <bdi className="font-medium break-all">{file.name}</bdi>
            <span className="text-[13px] text-fg-secondary">{formatBytes(file.size)}</span>
          </span>
        ) : (
          <span className="flex flex-col gap-1">
            <span className="font-medium">{t("documents.drop")}</span>
            <span className="text-[13px] text-fg-secondary">{t("documents.dropHint")}</span>
          </span>
        )}
        <input
          id={`${id}-file`}
          type="file"
          accept={accept}
          className="sr-only"
          onChange={(e) => pick(e.target.files?.[0])}
        />
      </label>
      {localError ? (
        <p role="alert" className="text-[13px]">
          {t(localError)}
        </p>
      ) : null}

      <Field
        id={`${id}-kind`}
        label={t("documents.kind")}
        error={fields.includes("kind") ? fieldMessage(upload.error, "kind") : undefined}
      >
        <Select id={`${id}-kind`} name="kind" defaultValue={kinds[0]}>
          {kinds.map((k) => (
            <option key={k} value={k}>
              {t(`documents.kind.${k}` as const)}
            </option>
          ))}
        </Select>
      </Field>
      <Field id={`${id}-title`} label={t("documents.titleLabel")} hint={t("documents.titleHint")}>
        <Input id={`${id}-title`} name="title" maxLength={200} autoComplete="off" />
      </Field>

      {upload.isError ? (
        fields.includes("file") ? (
          <p role="alert" className="text-[13px]">
            {fieldMessage(upload.error, "file")}
          </p>
        ) : fields.length === 0 ? (
          <FormError error={upload.error} />
        ) : null
      ) : null}
      <Button
        type="submit"
        variant="primary"
        pending={upload.isPending}
        disabled={upload.isPending}
      >
        {upload.isPending ? t("documents.uploading") : t("documents.upload")}
      </Button>
    </form>
  );
}
