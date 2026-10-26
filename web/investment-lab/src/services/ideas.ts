import type { IdeaService, IdeaInput, InvestmentIdea, InvestmentTracking } from "../types/investment";
export class HTTPIdeaService implements IdeaService {
  async status(id: string): Promise<InvestmentTracking> {
    const response = await fetch(`/api/ideas/${encodeURIComponent(id)}/status`, { cache: "no-store", signal: AbortSignal.timeout(15000) });
    if (!response.ok) throw new Error(response.status === 401 ? "Session expired. Sign in again." :
      response.status === 429 ? "Status checks are rate limited. Try again shortly." : "Status unavailable. Last known details may be out of date.");
    return response.json();
  }
  async create(input: IdeaInput, operationKey: string): Promise<InvestmentIdea> {
    const response = await fetch("/api/ideas", { method: "POST", headers: {
      "Content-Type": "application/json", "Idempotency-Key": operationKey,
    }, body: JSON.stringify(input) });
    if (!response.ok) throw new Error(response.status === 401 ? "Session expired. Sign in again." :
      response.status === 409 ? "This request conflicts with a previous submission. Try saving again." :
      response.status === 429 ? "Too many requests. Wait a moment before retrying." : "Idea was not saved. Check your input and backend connection.");
    return response.json();
  }
}
