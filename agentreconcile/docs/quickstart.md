# Quick start

## 1. Start the stack
```sh
make env                 # random credentials in .env (git-ignored, mode 600)
make up                  # PostgreSQL, migrations, API, worker, synthetic ticket provider
set -a; source .env; set +a
curl -s http://127.0.0.1:8091/readyz
```

## 2. Reproduce a lost response by hand
Arm a one-shot fault in the ticket lab. The provider will commit the ticket and
then drop the connection:
```sh
curl -s -X POST -H "Authorization: Bearer $AR_TICKET_TOKEN" http://127.0.0.1:8092/__faults \
  -d '{"provider":"plain","correlation_id":"quickstart-1","mode":"lost_response","remaining":1,"delay_ms":0}'
```
Register the operation:
```sh
curl -s -X POST -H "Authorization: Bearer $AR_API_TOKEN" http://127.0.0.1:8091/v1/operations \
  -d '{"workflow_id":"quickstart","idempotency_key":"quickstart-1","provider":"plain","operation_type":"ticket.create",
       "correlation_id":"quickstart-1","payload":{"customer_reference":"104","title":"Failed payment","body":"Synthetic"},
       "verification_policy":{}}'
```
Copy the `id`, then look at the evidence:
```sh
ID=<id>
docker compose run --rm -T --no-deps demo operations inspect $ID
```
The attempt has `"transport":"ambiguous"`, the audit trail contains
`attempt_became_ambiguous`, and the decision `confirm_completed` cites the
observation of the existing ticket. Count the provider's actual tickets:
```sh
curl -s -H "Authorization: Bearer $AR_TICKET_TOKEN" "http://127.0.0.1:8092/__entities?external_reference=$ID"
# {"external_reference":"…","committed_tickets":1,"visible_tickets":1}
```

## 3. Submit it again
Re-sending the identical request returns the same `id`; nothing new is
dispatched. Changing the title under the same key returns `409`.

## 4. Try a provider that cannot verify
Repeat step 2 with `"provider":"opaque"` (and a new key and correlation ID).
The operation goes to `UNKNOWN`, then to `MANUAL_REVIEW`, with exactly one
dispatch attempt. Resolve it as the operator:
```sh
docker compose run --rm -T --no-deps -e AR_OPERATOR_TOKEN demo operations approve $ID \
  --action=attest_completed --version=<version from inspect> --reason="seen in provider console" --entity=TICKET-1
```

## 5. Run everything
`make demo` runs all of this, plus restarts during flight. `docker compose
down -v` removes the stack and its data.
