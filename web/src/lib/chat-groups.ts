export type GroupKey = "pinned" | "today" | "yesterday" | "week" | "month" | `older:${string}`;

type Chat = { pinned: boolean; last_message_at: string };

const dayMs = 24 * 60 * 60 * 1000;

function dayNumber(ms: number, timeZone: string): number {
  const date = new Intl.DateTimeFormat("en-CA", {
    timeZone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date(ms));
  return Math.floor(Date.parse(`${date}T00:00:00Z`) / dayMs);
}

export function groupKey(chat: Chat, now: Date, timeZone = "UTC"): GroupKey {
  if (chat.pinned) return "pinned";
  const at = Date.parse(chat.last_message_at);
  const age = dayNumber(now.getTime(), timeZone) - dayNumber(at, timeZone);
  if (age <= 0) return "today";
  if (age === 1) return "yesterday";
  if (age < 7) return "week";
  if (age < 30) return "month";
  const month = new Intl.DateTimeFormat("en-CA", {
    timeZone,
    year: "numeric",
    month: "2-digit",
  }).format(new Date(at));
  return `older:${month}`;
}

export function groupChats<T extends Chat>(
  chats: readonly T[],
  now = new Date(),
  timeZone = "UTC",
) {
  const groups: { key: GroupKey; items: T[] }[] = [];
  for (const chat of chats) {
    const key = groupKey(chat, now, timeZone);
    const group = groups.find((g) => g.key === key);
    if (group) group.items.push(chat);
    else groups.push({ key, items: [chat] });
  }
  const pinned = groups.findIndex((g) => g.key === "pinned");
  if (pinned > 0) groups.unshift(...groups.splice(pinned, 1));
  return groups;
}
