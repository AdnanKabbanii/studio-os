import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, toRequestError } from "./client";
import type { components } from "./schema";

type Schemas = components["schemas"];
export type BriefCheck = Schemas["BriefCheckDTO"];
export type BriefCheckSummary = Schemas["BriefCheckSummaryDTO"];
export type BriefItem = Schemas["BriefItemDTO"];
export type BriefItemStatus = BriefItem["status"];
export type BriefScore = Schemas["BriefScoreDTO"];
export type BriefCheckStatus = BriefCheck["status"];
export type BriefEvidence = Schemas["BriefEvidenceDTO"];
export type BriefCheckDocument = Schemas["BriefCheckDocumentDTO"];

export const briefItemStatuses = {
  present: true,
  unclear: true,
  missing: true,
  not_applicable: true,
} as const satisfies Record<BriefItemStatus, true>;

export const briefKeys = {
  list: (code: string) => ["brief-checks", code] as const,
  one: (id: string) => ["brief-check", id] as const,
};

export const finished = (s: BriefCheckStatus) => s === "completed" || s === "failed";

// A check takes a minute or two; poll only while one is queued or running.
const pollEvery = 2000;

export function useBriefTemplates() {
  return useQuery({
    queryKey: ["brief-templates"],
    queryFn: async () => {
      const res = await api.GET("/brief-templates");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useBriefChecks(code: string) {
  return useQuery({
    queryKey: briefKeys.list(code),
    queryFn: async () => {
      const res = await api.GET("/projects/{code}/brief-checks", { params: { path: { code } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
    refetchInterval: (q) => (q.state.data?.some((c) => !finished(c.status)) ? pollEvery : false),
  });
}

export function useBriefCheck(id: string | undefined) {
  return useQuery({
    queryKey: briefKeys.one(id ?? ""),
    enabled: id !== undefined,
    queryFn: async () => {
      const res = await api.GET("/brief-checks/{id}", { params: { path: { id: id ?? "" } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    refetchInterval: (q) => (q.state.data && !finished(q.state.data.status) ? pollEvery : false),
  });
}

export function useStartBriefCheck(code: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: Schemas["StartBriefCheckInputBody"]) => {
      const res = await api.POST("/projects/{code}/brief-checks", {
        params: { path: { code } },
        body,
      });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: (check) => {
      queryClient.setQueryData(briefKeys.one(check.id), check);
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: briefKeys.list(code) }),
        queryClient.invalidateQueries({ queryKey: ["documents"] }),
      ]);
    },
  });
}

export function useReviewBriefField(check: BriefCheck) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      key,
      ...body
    }: { key: string } & Schemas["ReviewBriefFieldInputBody"]) => {
      const res = await api.POST("/brief-checks/{id}/fields/{key}/review", {
        params: { path: { id: check.id, key } },
        body,
      });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: (updated) => {
      queryClient.setQueryData(briefKeys.one(updated.id), updated);
      return queryClient.invalidateQueries({ queryKey: briefKeys.list(updated.project_code) });
    },
  });
}

export function evidenceURL(ev: BriefEvidence, docs: BriefCheckDocument[]): string | undefined {
  const d = docs.find((x) => x.number === ev.document);
  if (!d) return undefined;
  const page = d.text_unit === "page" || d.text_unit === undefined ? `#page=${ev.page}` : "";
  return `/api/documents/${d.document_id}/versions/${d.version}/file?inline=true${page}`;
}
