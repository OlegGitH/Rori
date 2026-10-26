import { loadProviderAdvisor, type ProviderAdvisor } from "@/services/provider-advisor";
import { sessionWorkerService } from "@/services/session-workers";
import { apinexService, type APINexBalance } from "@/services/apinex";
import type { SessionWorker } from "@/types/session-workers";

/** No credentials or synthetic account balances cross this read-only boundary. */
export interface UsageWidgetService {
  advisor(signal: AbortSignal): Promise<ProviderAdvisor>;
  workers(signal: AbortSignal): Promise<SessionWorker[]>;
  allowance(signal: AbortSignal): Promise<{ data: APINexBalance; fetched_at: string }>;
}
export const usageWidgetService: UsageWidgetService = {
  advisor: signal => loadProviderAdvisor(30, signal),
  workers: signal => sessionWorkerService.list(signal),
  allowance: signal => apinexService.balance(signal),
};
