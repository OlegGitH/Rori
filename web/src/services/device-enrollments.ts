import type { DeviceEnrollment } from "@/types/auth";

export type CreateDeviceEnrollment = {
  name: string; capabilities: string[]; workspace: string; server_url: string;
  expires_minutes: number;
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, { ...init, cache: "no-store", headers: { "Content-Type": "application/json", ...init?.headers } });
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as { error?: string };
    throw new Error(body.error ?? `Request failed (${response.status})`);
  }
  return response.json() as Promise<T>;
}

export const deviceEnrollmentService = {
  list: () => request<DeviceEnrollment[]>("/api/control-plane/device-enrollments"),
  create: (input: CreateDeviceEnrollment) => request<DeviceEnrollment>("/api/control-plane/device-enrollments", { method: "POST", body: JSON.stringify(input) }),
  revoke: (id: string) => request(`/api/control-plane/device-enrollments/${encodeURIComponent(id)}/revoke`, { method: "POST" }),
};
