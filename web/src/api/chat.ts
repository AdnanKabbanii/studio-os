import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, toRequestError } from "./client";
import type { components } from "./schema";
import { readEvents } from "./sse";

type Schemas = components["schemas"];
export type ConversationSummary = Schemas["ConversationSummaryDTO"];
export type Conversation = Schemas["ConversationDTO"];
export type ChatMessage = Schemas["MessageDTO"];
export type Citation = Schemas["CitationDTO"];
export type ChatAttachment = Schemas["ChatAttachmentDTO"];
export type Rating = Schemas["FeedbackDTO"]["rating"];

export const chatKeys = {
  list: (q: string) => ["conversations", q] as const,
  one: (id: string) => ["conversation", id] as const,
};

export function useConversations(q = "") {
  return useQuery({
    queryKey: chatKeys.list(q),
    queryFn: async () => {
      const res = await api.GET("/conversations", { params: { query: q ? { q } : {} } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data.items;
    },
  });
}

export function useConversation(id: string) {
  return useQuery({
    queryKey: chatKeys.one(id),
    queryFn: async () => {
      const res = await api.GET("/conversations/{id}", { params: { path: { id } } });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useSendMessage() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: Schemas["SendMessageInputBody"]) => {
      const res = await api.POST("/chat/messages", { body });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: ({ conversation, message }) => {
      queryClient.setQueryData<Conversation>(chatKeys.one(conversation.id), (old) =>
        old ? { ...old, messages: [...old.messages, message] } : old,
      );
      return queryClient.invalidateQueries({ queryKey: ["conversations"] });
    },
  });
}

export function useUpdateConversation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, ...body }: { id: string; title?: string; pinned?: boolean }) => {
      const res = await api.PATCH("/conversations/{id}", { params: { path: { id } }, body });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
    onSuccess: (summary) => {
      queryClient.setQueryData<Conversation>(chatKeys.one(summary.id), (old) =>
        old
          ? { ...old, ...(summary.title ? { title: summary.title } : {}), pinned: summary.pinned }
          : old,
      );
      return queryClient.invalidateQueries({ queryKey: ["conversations"] });
    },
  });
}

export function useArchiveConversation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => {
      const res = await api.POST("/conversations/{id}/archive", { params: { path: { id } } });
      if (res.error) throw toRequestError(res.error, res.response);
    },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["conversations"] }),
  });
}

export function useUploadAttachment() {
  return useMutation({
    mutationFn: async (file: File) => {
      const form = new FormData();
      form.append("file", file);
      const res = await api.POST("/chat/attachments", {
        body: { file: file.name },
        bodySerializer: () => form,
      });
      if (res.error) throw toRequestError(res.error, res.response);
      return res.data;
    },
  });
}

export function useRateMessage(conversationId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      rating,
      comment,
    }: {
      id: string;
      rating: Rating;
      comment?: string;
    }) => {
      const res = await api.PUT("/messages/{id}/feedback", {
        params: { path: { id } },
        body: { rating, ...(comment ? { comment } : {}) },
      });
      if (res.error) throw toRequestError(res.error, res.response);
      return { id, rating, comment };
    },
    onSuccess: ({ id, rating, comment }) =>
      queryClient.setQueryData<Conversation>(chatKeys.one(conversationId), (old) =>
        old
          ? {
              ...old,
              messages: old.messages.map((m) =>
                m.id === id ? { ...m, feedback: { rating, ...(comment ? { comment } : {}) } } : m,
              ),
            }
          : old,
      ),
  });
}

export type ReplyHandlers = {
  onDelta: (text: string) => void;
  onMessage: (message: ChatMessage) => void;
  onTitle: (title: string) => void;
  onError: (code: string) => void;
};

// streamReply reads the answer as server-sent events. Aborting the signal stops the answer;
// the server saves whatever was written.
export async function streamReply(
  conversationId: string,
  handlers: ReplyHandlers,
  signal: AbortSignal,
) {
  const res = await fetch(`/api/conversations/${encodeURIComponent(conversationId)}/reply`, {
    method: "POST",
    headers: { Accept: "text/event-stream" },
    signal,
  });
  if (!res.ok || !res.body) {
    handlers.onError(res.status === 401 ? "unauthenticated" : "internal");
    return;
  }
  for await (const event of readEvents(res.body)) {
    const data: unknown = JSON.parse(event.data);
    switch (event.event) {
      case "delta":
        handlers.onDelta((data as Schemas["ReplyDelta"]).text);
        break;
      case "message":
        handlers.onMessage(data as ChatMessage);
        break;
      case "title":
        handlers.onTitle((data as Schemas["ReplyTitle"]).title);
        break;
      case "error":
        handlers.onError((data as Schemas["ReplyError"]).code);
        break;
    }
  }
}

export const attachmentURL = (id: string, inline = false) =>
  `/api/chat/attachments/${id}/file${inline ? "?inline=true" : ""}`;

export function citationURL(c: Citation): string | undefined {
  const page = c.start_page && c.unit === "page" ? `#page=${c.start_page}` : "";
  if (c.document_id && c.version)
    return `/api/documents/${c.document_id}/versions/${c.version}/file?inline=true${page}`;
  if (c.attachment_id) return `${attachmentURL(c.attachment_id, true)}${page}`;
  return undefined;
}
