export interface VaultCredential {
  id: string;
  provider: string;
  label: string;
  base_url: string;
  workspace_id: string;
  last_four: string;
  status: "active" | "revoked";
  key_version: number;
  created_at: string;
  updated_at: string;
  last_used_at: string | null;
  last_tested_at: string | null;
  last_test_status: "connected" | "failed" | null;
  last_test_model: string;
  last_test_latency_ms: number | null;
}

export interface CreateVaultCredential {
  provider: string;
  label: string;
  base_url: string;
  workspace_id: string;
  secret: string;
}

export interface VaultCredentialTestResult {
  provider: string;
  model: string;
  status: "connected" | "failed";
  latency_ms: number;
  checked_at: string;
  error?: string;
  http_status?: number;
  error_category?: "billing" | "rate_limit" | "authentication" | "model" | "request" | "unavailable";
  retryable?: boolean;
  retry_after_seconds?: number;
}
