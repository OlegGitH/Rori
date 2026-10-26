import type { CreateVaultCredential, VaultCredential, VaultCredentialTestResult } from "@/types/vault";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/control-plane/vault/credentials${path}`, {
    ...init,
    cache: "no-store",
    headers: { "Content-Type": "application/json", ...init?.headers },
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({ error: "Credential vault request failed" }));
    throw new Error(typeof body.error === "string" ? body.error : "Credential vault request failed");
  }
  return response.json() as Promise<T>;
}

export const vaultService = {
  list: () => request<VaultCredential[]>(""),
  create: (input: CreateVaultCredential) => request<VaultCredential>("", { method: "POST", body: JSON.stringify(input) }),
  rotate: (id: string, secret: string, baseURL: string, workspaceID = "") => request<VaultCredential>(`/${encodeURIComponent(id)}/rotate`, { method: "POST", body: JSON.stringify({ secret, base_url: baseURL, workspace_id: workspaceID }) }),
  test: async (id: string, model: string, workspaceID = ""): Promise<VaultCredentialTestResult> => {
    const response = await fetch(`/api/control-plane/vault/credentials/${encodeURIComponent(id)}/test`, {
      method: "POST", cache: "no-store", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ model, workspace_id: workspaceID }),
    });
    const payload = await response.json().catch(() => ({ error: "Credential test failed" })) as Partial<VaultCredentialTestResult> & { error?: string };
    if (payload.status === "failed" && payload.model && payload.provider) return payload as VaultCredentialTestResult;
    if (!response.ok) throw new Error(payload.error ?? "Credential test failed");
    return payload as VaultCredentialTestResult;
  },
  revoke: (id: string) => request<VaultCredential>(`/${encodeURIComponent(id)}`, { method: "DELETE" }),
};
