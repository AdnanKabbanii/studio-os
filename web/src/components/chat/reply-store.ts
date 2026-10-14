import type { QueryClient } from "@tanstack/react-query";
import { useSyncExternalStore } from "react";
import { type Conversation, chatKeys, streamReply } from "../../api/chat";

export type ReplyState =
  | { status: "idle"; error?: string | undefined }
  | { status: "thinking" | "writing"; text: string };

const idle: ReplyState = { status: "idle" };
const states = new Map<string, ReplyState>();
const controllers = new Map<string, AbortController>();
const listeners = new Set<() => void>();

function set(id: string, state: ReplyState) {
  states.set(id, state);
  for (const l of listeners) l();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

// Replies live outside React so an answer keeps streaming while the person moves between pages.
export function useReplyState(conversationId: string): ReplyState {
  return useSyncExternalStore(subscribe, () => states.get(conversationId) ?? idle);
}

export function stopReply(conversationId: string) {
  controllers.get(conversationId)?.abort();
}

function refresh(queryClient: QueryClient, conversationId: string) {
  void queryClient.invalidateQueries({ queryKey: chatKeys.one(conversationId) });
  void queryClient.invalidateQueries({ queryKey: ["conversations"] });
  void queryClient.invalidateQueries({ queryKey: ["me"] });
}

export async function startReply(conversationId: string, queryClient: QueryClient) {
  if (controllers.has(conversationId)) return;
  const controller = new AbortController();
  controllers.set(conversationId, controller);
  set(conversationId, { status: "thinking", text: "" });
  let error: string | undefined;
  let text = "";
  let settled = false;
  // The answer is over once its message arrives; the stream stays open only for the chat's title,
  // and the person can already send the next message.
  const settle = () => {
    if (settled) return;
    settled = true;
    if (controllers.get(conversationId) !== controller) return;
    controllers.delete(conversationId);
    set(conversationId, { status: "idle", error });
  };
  try {
    await streamReply(
      conversationId,
      {
        onDelta: (delta) => {
          text += delta;
          set(conversationId, { status: "writing", text });
        },
        onMessage: (message) => {
          queryClient.setQueryData<Conversation>(chatKeys.one(conversationId), (old) =>
            old ? { ...old, messages: [...old.messages, message] } : old,
          );
          settle();
        },
        onTitle: (title) => {
          queryClient.setQueryData<Conversation>(chatKeys.one(conversationId), (old) =>
            old ? { ...old, title } : old,
          );
          void queryClient.invalidateQueries({ queryKey: ["conversations"] });
        },
        onError: (code) => {
          if (code !== "canceled") error = code;
        },
      },
      controller.signal,
    );
  } catch {
    if (!controller.signal.aborted && !settled) error = "network";
  } finally {
    settle();
    if (controller.signal.aborted) {
      // The server saves a stopped answer a moment after the connection closes, then names the chat.
      setTimeout(() => refresh(queryClient, conversationId), 800);
      setTimeout(() => refresh(queryClient, conversationId), 5000);
    } else {
      refresh(queryClient, conversationId);
    }
  }
}

export function clearReplyError(conversationId: string) {
  if (states.get(conversationId)?.status === "idle") set(conversationId, idle);
}
