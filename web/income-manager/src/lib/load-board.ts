import { backend, projectID } from "./backend";
import type { Board } from "../types";
import { researchSearchStatus } from "./capabilities";

/** UI capability metadata comes from the tool registry, never from a mock. */
export async function incomeBoardResponse(): Promise<Response> {
  const [response, registry] = await Promise.all([
    backend(`/v1/projects/${projectID()}/income`),
    backend("/v1/tools").catch(() => null),
  ]);
  if (!response.ok) return response;
  const board: Board = await response.json();
  board.search_status = "unknown";
  if (registry?.ok) {
    board.search_status = researchSearchStatus(await registry.json().catch(() => null));
  }
  return Response.json(board);
}
