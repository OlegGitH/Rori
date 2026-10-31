/** One replaceable observation at a time, with a finite wait and owned cleanup. */
export class RequestLane {
  private active: { controller: AbortController; dispose: () => void } | null = null;

  get pending() { return this.active !== null; }

  cancel() {
    const previous = this.active;
    this.active = null;
    previous?.controller.abort();
    previous?.dispose();
  }

  begin(timeoutMs: number) {
    this.cancel();
    const ticket = { controller: new AbortController(), dispose: () => {} };
    this.active = ticket;
    const { signal } = ticket.controller;
    let rejectAborted!: (reason: unknown) => void;
    const aborted = new Promise<never>((_, reject) => { rejectAborted = reject; });
    const onAbort = () => rejectAborted(signal.reason);
    signal.addEventListener("abort", onAbort, { once: true });
    const timeout = new Error("Request timed out; try again.");
    timeout.name = "TimeoutError";
    const timer = setTimeout(() => ticket.controller.abort(timeout), timeoutMs);
    ticket.dispose = () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", onAbort);
    };
    return {
      signal,
      isCurrent: () => this.active === ticket,
      run: <T>(load: (signal: AbortSignal) => Promise<T>) => Promise.race([load(signal), aborted]),
      finish: () => {
        ticket.dispose();
        if (this.active === ticket) this.active = null;
      },
    };
  }
}
