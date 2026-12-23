import type { Approval } from "@/types/control-plane";

type Proposal = Pick<Approval, "proposal" | "proposalHash">;

/** Approving something nobody could read is not an approval. */
export const canApprove = (request: Proposal) => Boolean(request.proposal && request.proposalHash);

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

/** Quotes any argument that would be ambiguous, or could hide characters, as plain text. */
export const showArgument = (value: string) => /^[A-Za-z0-9_@%+=:,./-]+$/.test(value)
  ? value
  : JSON.stringify(value).replace(/[^\x20-\x7e]/g, (character) => `\\u${character.charCodeAt(0).toString(16).padStart(4, "0")}`);

function commandOf(proposal: Record<string, unknown>) {
  const input = proposal.input;
  if (proposal.action !== "command.run" || !isRecord(input) || !Array.isArray(input.argv) || !input.argv.every((item) => typeof item === "string")) return undefined;
  return { line: (input.argv as string[]).map(showArgument).join(" "), cwd: typeof input.cwd === "string" && input.cwd ? input.cwd : "." };
}

/** The exact saved request an approval covers. */
export function ExactProposal({ request }: { request: Proposal }) {
  if (!canApprove(request)) return <p role="alert" className="mt-3 rounded-md border border-warn-line bg-warn-soft px-3 py-2 text-xs text-warn">The exact request is unavailable, so it cannot be approved. Refresh and try again.</p>;
  const proposal = request.proposal!;
  const command = commandOf(proposal);
  const payload = <pre aria-label="Exact proposed payload" className="max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-md border border-line bg-canvas px-3 py-2 font-mono text-[11px] leading-5 text-ink">{JSON.stringify(proposal, null, 2)}</pre>;
  return <div className="mt-3 min-w-0">
    <span className="mb-1 block text-[10px] text-faint">{command ? "Exact command" : "Exact request"}</span>
    {command ? <>
      <pre aria-label="Exact command" className="max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-md border border-line bg-canvas px-3 py-2 font-mono text-xs leading-5 text-ink">{command.line}</pre>
      <p className="mt-1 text-[11px] text-muted">In workspace folder <code className="break-all">{showArgument(command.cwd)}</code></p>
      <details className="mt-2 text-xs text-ink-2"><summary className="cursor-pointer">Full saved proposal</summary><div className="mt-2">{payload}</div></details>
    </> : payload}
    <p className="mt-2 break-all font-mono text-[10px] text-faint">SHA-256 {request.proposalHash}</p>
  </div>;
}
