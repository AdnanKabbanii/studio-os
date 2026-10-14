import type { ReactNode } from "react";
import { errorCode } from "../api/client";
import { isMessageKey, useI18n } from "../i18n";
import { Button } from "./ui/button";
import { Card } from "./ui/layout";
import { StatusDot } from "./ui/status";

export function useErrorMessage() {
  const { t } = useI18n();
  return (err: unknown) => {
    const key = `error.${errorCode(err)}`;
    return isMessageKey(key) ? t(key) : t("error.internal");
  };
}

export function useFieldError() {
  const { t } = useI18n();
  const message = useErrorMessage();
  return (err: unknown, field: string) => {
    const key = `error.invalid_${field}`;
    return isMessageKey(key) ? t(key) : message(err);
  };
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const { t } = useI18n();
  const message = useErrorMessage();
  return (
    <Card className="flex flex-col items-start gap-4 p-6">
      <div className="flex items-center gap-2">
        <StatusDot tone="red" />
        <span className="font-medium">{t("error.title")}</span>
      </div>
      <p className="text-fg-secondary">{message(error)}</p>
      {onRetry ? (
        <Button size="sm" onClick={onRetry}>
          {t("error.retry")}
        </Button>
      ) : null}
    </Card>
  );
}

export function FormError({ error }: { error: unknown }) {
  const message = useErrorMessage();
  return (
    <div
      role="alert"
      className="flex items-center gap-2 rounded-md bg-recessed px-3 py-2.5 text-[13px]"
    >
      <StatusDot tone="red" />
      {message(error)}
    </div>
  );
}

export function EmptyState({
  title,
  body,
  action,
  visual,
}: {
  title: string;
  body?: string;
  action?: ReactNode;
  visual?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-16 text-center">
      {visual ? <div className="mb-5">{visual}</div> : null}
      <p className="text-[16px] font-medium ltr:tracking-[-0.01em]">{title}</p>
      {body ? <p className="max-w-[44ch] text-fg-secondary">{body}</p> : null}
      {action ? <div className="mt-4">{action}</div> : null}
    </div>
  );
}
