# 0010 — Deployment and concurrency assumptions for v0.x

**Status:** accepted

## Decision
The first versions assume:

1. **One PostgreSQL primary** with synchronous commit. Read replicas are not
   used for decisions.
2. **Clocks.** Leases use the database clock. Evidence freshness compares
   provider timestamps with the worker clock, with a 30s/5s window. NTP-level
   synchronization is assumed; worse skew delays confirmation but never makes
   it wrong.
3. **Bounded calls.** Provider timeout ≤ lease / 2 (enforced at startup).
4. **Workers are interchangeable.** Any worker may claim any tenant's work
   unless `AR_WORKER_TENANT` restricts it.
5. **Adapters are compiled in** and configured by the operator. There is no
   dynamic plugin loading.
6. **Moderate volume.** No load test has been done yet. A one-row claim per
   step and per-operation lookups are acceptable at MVP volume.
7. **The API is stateless** and safe to run as several replicas. Migrations run
   once per release as a separate step, and the API refuses readiness until
   the schema matches.

## Revisit when
Throughput exceeds what one primary can claim, a provider needs heartbeated
long-running calls, multi-region deployment is needed, or tenants need
isolated worker pools.
