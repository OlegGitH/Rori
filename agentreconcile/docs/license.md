# License recommendation

The repository includes the Apache License 2.0 in [LICENSE](../LICENSE),
following the recommendation below. The choice is the owner's: replace the file
before the first public release if you decide differently. Nothing is licensed
to anyone until the code is published.

**Recommendation: Apache License 2.0** for the open-source core.

- It is permissive enough for companies to embed the client and run the
  service, which matters for an infrastructure component that agents call.
- It includes an explicit patent grant and patent-retaliation clause, which
  enterprise adopters expect from infrastructure software.
- It is compatible with the dependencies used here (pgx: MIT; goose: MIT;
  OpenTelemetry Go and the Prometheus client: Apache-2.0; google/uuid:
  BSD-3-Clause).

Alternatives considered:

| License | Why not (for now) |
|---|---|
| MIT | Equally permissive, but has no patent grant |
| AGPL-3.0 | Protects against hosted forks, but deters exactly the self-hosting adopters the core is for |
| BSL / source-available | Incompatible with "the open-source core should remain useful independently" |

If commercial features are built later, keep them in a separate repository or
directory under a commercial license rather than relicensing the core.
