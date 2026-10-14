import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, toRequestError } from "./client";
import type { components } from "./schema";

type Schemas = components["schemas"];
export type AssistantSummary = Schemas["AssistantSummaryDTO"];
export type Assistant = Schemas["AssistantDTO"];
export type AssistantTemplate = Schemas["AssistantTemplateDTO"];
export type AssistantVersion = Schemas["AssistantVersionDTO"];
export type AssistantBody = Schemas["AssistantBody"];
export type AssistantKnowledge = Assistant["knowledge"];
export type AssistantEffort = Assistant["effort"];

export const assistantKnowledge = {
  library: true,
  selected: true,
  none: true,
} as const satisfies Record<AssistantKnowledge, true>;

export const assistantEfforts = {
  low: true,
  medium: true,
  high: true,
} as const satisfies Record<AssistantEffort, true>;

// Each assistant is billed under its own Claude route, "assistant.<key>".
export const assistantRoutePrefix = "assistant.";

export const assistantKeys = {
  list: (archived: boolean) => ["assistants", archived] as const,
  one: (id: string) => ["assistant", id] as const,
  versions: (id: string) => ["assistant-versions", id] as const,
  templates: ["assistant-templates"] as const,
};

export function useAssistants(includeArchived = false) {
  return useQuery({
    queryKey: assistantKeys.list(includeArchived),
    queryFn: async () => {
      const res = await api.GET("/assistants", {
        params: { query: includeArchived ? { include_archived: true } : {} },
      });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useAssistant(id: string | undefined) {
  return useQuery({
    queryKey: assistantKeys.one(id ?? ""),
    enabled: id !== undefined && id !== "",
    queryFn: async () => {
      const res = await api.GET("/assistants/{id}", { params: { path: { id: id ?? "" } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useAssistantVersions(id: string, enabled: boolean) {
  return useQuery({
    queryKey: assistantKeys.versions(id),
    enabled,
    queryFn: async () => {
      const res = await api.GET("/assistants/{id}/versions", { params: { path: { id } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useAssistantTemplates(enabled: boolean) {
  return useQuery({
    queryKey: assistantKeys.templates,
    enabled,
    staleTime: Number.POSITIVE_INFINITY,
    queryFn: async () => {
      const res = await api.GET("/assistant-templates");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useCreateAssistant() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: AssistantBody) => {
      const res = await api.POST("/assistants", { body });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: (a) => {
      queryClient.setQueryData(assistantKeys.one(a.id), a);
      return queryClient.invalidateQueries({ queryKey: ["assistants"] });
    },
  });
}

export function useUpdateAssistant(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: AssistantBody) => {
      const res = await api.PUT("/assistants/{id}", { params: { path: { id } }, body });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: (a) => {
      queryClient.setQueryData(assistantKeys.one(a.id), a);
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: ["assistants"] }),
        queryClient.invalidateQueries({ queryKey: assistantKeys.versions(id) }),
      ]);
    },
  });
}

export function useArchiveAssistant() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const res = await api.POST("/assistants/{id}/archive", { params: { path: { id } } });
      if (res.error) throw toRequestError(res.error, res.response);
    },
    onSuccess: (_, id) =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: ["assistants"] }),
        queryClient.invalidateQueries({ queryKey: assistantKeys.one(id) }),
      ]),
  });
}
