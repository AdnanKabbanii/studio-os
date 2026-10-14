import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { DateRange } from "../lib/periods";
import {
  api,
  type CreateClientBody,
  type CreateProjectBody,
  type DepartmentBody,
  type DocumentKind,
  type Status,
  toRequestError,
} from "./client";

export type ProjectFilters = { unit_id?: string; status?: Status };

export const keys = {
  me: ["me"] as const,
  reference: ["reference"] as const,
  clients: ["clients"] as const,
  projects: (filters: ProjectFilters) => ["projects", filters] as const,
  project: (code: string) => ["project", code] as const,
  usage: (range: DateRange) => ["usage", range] as const,
  departments: ["departments"] as const,
  users: ["users"] as const,
  spendingCaps: ["spending-caps"] as const,
  documents: (scope: DocumentScope) => ["documents", scope] as const,
  document: (id: string) => ["document", id] as const,
};

export type DocumentScope = { project: string } | { library: true };

export function useMe() {
  return useQuery({
    queryKey: keys.me,
    staleTime: Number.POSITIVE_INFINITY,
    queryFn: async () => {
      const res = await api.GET("/me");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useReference() {
  return useQuery({
    queryKey: keys.reference,
    staleTime: Number.POSITIVE_INFINITY,
    queryFn: async () => {
      const res = await api.GET("/reference");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useClients() {
  return useQuery({
    queryKey: keys.clients,
    queryFn: async () => {
      const res = await api.GET("/clients", { params: { query: { limit: 500 } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useProjects(filters: ProjectFilters) {
  return useQuery({
    queryKey: keys.projects(filters),
    placeholderData: keepPreviousData,
    queryFn: async () => {
      const res = await api.GET("/projects", { params: { query: { ...filters, limit: 200 } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useProject(code: string) {
  return useQuery({
    queryKey: keys.project(code),
    queryFn: async () => {
      const res = await api.GET("/projects/{code}", { params: { path: { code } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useCreateProject() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateProjectBody) => {
      const res = await api.POST("/projects", { body });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: (project) => {
      queryClient.setQueryData(keys.project(project.code), project);
      return queryClient.invalidateQueries({ queryKey: ["projects"] });
    },
  });
}

export function useCreateClient() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: CreateClientBody) => {
      const res = await api.POST("/clients", { body });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: keys.clients }),
  });
}

export function useUsage(range: DateRange) {
  return useQuery({
    queryKey: keys.usage(range),
    placeholderData: keepPreviousData,
    queryFn: async () => {
      const res = await api.GET("/usage", { params: { query: range } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useDepartments() {
  return useQuery({
    queryKey: keys.departments,
    queryFn: async () => {
      const res = await api.GET("/departments");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useUsers() {
  return useQuery({
    queryKey: keys.users,
    queryFn: async () => {
      const res = await api.GET("/users");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

function useInvalidateTeam() {
  const queryClient = useQueryClient();
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: keys.departments }),
      queryClient.invalidateQueries({ queryKey: keys.users }),
      queryClient.invalidateQueries({ queryKey: ["usage"] }),
      queryClient.invalidateQueries({ queryKey: keys.me }),
    ]);
}

export function useCreateDepartment() {
  const invalidate = useInvalidateTeam();
  return useMutation({
    mutationFn: async (body: DepartmentBody) => {
      const res = await api.POST("/departments", { body });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: invalidate,
  });
}

export function useSaveDepartment() {
  const invalidate = useInvalidateTeam();
  return useMutation({
    mutationFn: async ({
      id,
      body,
      heads,
    }: {
      id: string;
      body: DepartmentBody;
      heads: string[];
    }) => {
      const params = { path: { id } };
      const updated = await api.PUT("/departments/{id}", { params, body });
      if (updated.error) throw toRequestError(updated.error, updated.response);
      const res = await api.PUT("/departments/{id}/heads", { params, body: { user_ids: heads } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSettled: invalidate,
  });
}

export function useArchiveDepartment() {
  const invalidate = useInvalidateTeam();
  return useMutation({
    mutationFn: async (id: string) => {
      const res = await api.POST("/departments/{id}/archive", { params: { path: { id } } });
      if (res.error) throw toRequestError(res.error, res.response);
    },
    onSuccess: invalidate,
  });
}

export function useSetUserDepartment() {
  const invalidate = useInvalidateTeam();
  return useMutation({
    mutationFn: async ({
      userId,
      departmentId,
    }: {
      userId: string;
      departmentId?: string | undefined;
    }) => {
      const res = await api.PUT("/users/{id}/department", {
        params: { path: { id: userId } },
        body: departmentId ? { department_id: departmentId } : {},
      });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: invalidate,
  });
}

// The typed body satisfies the schema; the serializer sends the real multipart form with the file.
function multipart(fields: Record<string, string | Blob | undefined>) {
  const form = new FormData();
  for (const [key, value] of Object.entries(fields)) {
    if (value !== undefined) form.append(key, value);
  }
  return () => form;
}

export function useDocuments(scope: DocumentScope) {
  return useQuery({
    queryKey: keys.documents(scope),
    queryFn: async () => {
      const res =
        "project" in scope
          ? await api.GET("/projects/{code}/documents", {
              params: { path: { code: scope.project } },
            })
          : await api.GET("/library/documents");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useDocument(id: string) {
  return useQuery({
    queryKey: keys.document(id),
    queryFn: async () => {
      const res = await api.GET("/documents/{id}", { params: { path: { id } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useUploadDocument() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      scope,
      file,
      kind,
      title,
    }: {
      scope: DocumentScope;
      file: File;
      kind: DocumentKind;
      title?: string;
    }) => {
      const body = { file: file.name, kind, ...(title ? { title } : {}) };
      const bodySerializer = multipart({ file, kind, title });
      const res =
        "project" in scope
          ? await api.POST("/projects/{code}/documents", {
              params: { path: { code: scope.project } },
              body,
              bodySerializer,
            })
          : await api.POST("/library/documents", { body, bodySerializer });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["documents"] }),
  });
}

export function useAddDocumentVersion() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ documentId, file }: { documentId: string; file: File }) => {
      const res = await api.POST("/documents/{id}/versions", {
        params: { path: { id: documentId } },
        body: { file: file.name },
        bodySerializer: multipart({ file }),
      });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: (doc) => {
      queryClient.setQueryData(keys.document(doc.id), doc);
      return queryClient.invalidateQueries({ queryKey: ["documents"] });
    },
  });
}

export function useSpendingCaps(enabled: boolean) {
  return useQuery({
    queryKey: keys.spendingCaps,
    enabled,
    queryFn: async () => {
      const res = await api.GET("/spending-caps");
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

function useSaveSpendingCaps<T>(save: (vars: T) => Promise<unknown>) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: save,
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: keys.spendingCaps }),
        queryClient.invalidateQueries({ queryKey: keys.me }),
      ]),
  });
}

// An empty amount removes the limit: the company default, or for one person, back to the default.
export function useSetDefaultSpendingCap() {
  return useSaveSpendingCaps(async (capUsd: string) => {
    const res = await api.PUT("/spending-caps/default", {
      body: capUsd ? { cap_usd: capUsd } : {},
    });
    if (res.error) throw toRequestError(res.error, res.response);
    return res.data;
  });
}

export function useSetUserSpendingCap() {
  return useSaveSpendingCaps(async ({ userId, capUsd }: { userId: string; capUsd: string }) => {
    const res = await api.PUT("/users/{id}/spending-cap", {
      params: { path: { id: userId } },
      body: capUsd ? { cap_usd: capUsd } : {},
    });
    if (res.error) throw toRequestError(res.error, res.response);
    return res.data;
  });
}
