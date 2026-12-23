export type ChannelKind = "email" | "telegram" | "webhook" | "api_call";
export type NotificationCategory = "tasks" | "providers" | "approvals" | "security" | "attention";

export type NotificationChannel = {
  id: string; ref: string; project_id: string; kind: ChannelKind; name: string; target: string;
  categories: NotificationCategory[]; status: "active" | "paused"; min_interval_seconds: number;
  has_secret: boolean; consecutive_failures: number; last_status: string; last_delivery_at: string | null; next_attempt_at: string | null;
};

export type NotificationChannelList = {
  channels: NotificationChannel[];
  /** Kinds this installation can deliver through; email needs a mail server. */
  kinds: ChannelKind[];
  categories: NotificationCategory[];
  default_categories: NotificationCategory[];
  default_intervals: Record<ChannelKind, number>;
};

export type NewChannel = {
  kind: ChannelKind; name: string; config: Record<string, unknown>; secret?: string;
  categories: NotificationCategory[]; min_interval_seconds: number;
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/control-plane/projects/${path}`, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(body.error ?? `Notification request failed (${response.status})`);
  }
  return response.json() as Promise<T>;
}

const base = (project: string) => `${encodeURIComponent(project)}/notification-channels`;

export const projectNotifications = {
  list: (project: string) => request<NotificationChannelList>(base(project)),
  /** A webhook's signing secret is returned once, here, and never again. */
  create: (project: string, channel: NewChannel) => request<{ channel: NotificationChannel; secret?: string }>(base(project), { method: "POST", body: JSON.stringify(channel) }),
  update: (project: string, id: string, patch: Partial<Pick<NotificationChannel, "name" | "categories" | "status" | "min_interval_seconds">>) =>
    request<{ channel: NotificationChannel }>(`${base(project)}/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(patch) }),
  remove: (project: string, id: string) => request<{ id: string }>(`${base(project)}/${encodeURIComponent(id)}`, { method: "DELETE" }),
  test: (project: string, id: string) => request<{ ok: boolean; status: string }>(`${base(project)}/${encodeURIComponent(id)}/test`, { method: "POST" }),
};
