// Submits one mission to a Rori API that uses the simulated model, waits for the
// reviewed result and checks every step of it. `make demo` runs this inside the
// console container, so Node.js is not needed on the host.
const base = (process.env.RORI_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");
const token = process.env.RORI_API_TOKEN;
const timeoutSeconds = Number(process.env.RORI_DEMO_TIMEOUT ?? 120);

function check(condition, message) {
  if (!condition) throw new Error(message);
}

async function api(path, body, headers = {}) {
  const response = await fetch(`${base}${path}`, {
    method: body ? "POST" : "GET",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", ...headers },
    body: body && JSON.stringify(body),
    signal: AbortSignal.timeout(15_000),
  });
  const text = await response.text();
  check(response.ok, `${path} answered HTTP ${response.status}: ${text.slice(0, 300)}`);
  return JSON.parse(text);
}

async function main() {
  check(token, "RORI_API_TOKEN is required");
  const mission = "Compare two ways to schedule jobs and recommend one.";
  const session = await api("/v1/sessions", { title: "Demo (simulated model output)" });
  const submitted = await api("/v1/runs", { session_id: session.id, message: mission }, { "Idempotency-Key": `demo-${session.id}` });
  console.log(`Mission submitted: ${mission}`);

  const deadline = Date.now() + timeoutSeconds * 1000;
  let run, status;
  for (;;) {
    run = await api(`/v1/runs/${submitted.id}`);
    if (run.status !== status) console.log(`  run ${(status = run.status)}`);
    if (["completed", "failed", "canceled"].includes(status)) break;
    check(Date.now() < deadline, `the run is still ${status} after ${timeoutSeconds} seconds`);
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  check(status === "completed", `the run ended as ${status}: ${run.error}`);

  // A run also completes when its specialist failed and nobody reviewed it.
  const jobs = await api(`/v1/jobs?run_id=${run.id}&limit=100`);
  const work = jobs.find((job) => !job.parent_job_id && job.assigned_role !== "critic");
  check(work?.status === "completed", `the specialist job did not complete: ${work?.error || work?.status || "missing"}`);
  const critic = jobs.find((job) => job.parent_job_id === work.id && job.assigned_role === "critic");
  check(critic?.status === "completed", `the critic did not review the result: ${critic?.error || critic?.status || "no critic job"}`);

  const reportOf = async (job) => (await api(`/v1/results/${job.result_id}`)).report;
  const specialistReport = await reportOf(work);
  const review = await reportOf(critic);
  check(specialistReport?.summary, "the specialist report is empty");
  check(review?.verdict, "the critic gave no verdict");
  for (const text of [specialistReport.summary, review.summary, run.answer]) {
    check(text.startsWith("Simulated "), "a model output is not marked as simulated; is this really the demo stack?");
  }

  console.log(`  ${work.ref} ${work.assigned_role}: ${specialistReport.summary}`);
  console.log(`  ${critic.ref} critic: verdict ${review.verdict}, score ${review.score}`);
  console.log(`  answer: ${run.answer}`);
  console.log("Reviewed result received. All model output above is SIMULATED.");
}

main().catch((error) => {
  console.error(`Demo mission failed: ${error.message}`);
  process.exitCode = 1;
});
