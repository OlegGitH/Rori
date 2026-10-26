#!/usr/bin/env python3
"""Minimal Python agent for AgentReconcile using only the standard library.

It turns "Create a support ticket for customer 104 about a failed payment."
into one logical operation and reports only what the recorded evidence supports.

    AR_API_TOKEN=... python3 examples/python-agent/agent.py --case lost_response

--case injects a one-shot fault into the synthetic ticket lab so the three
documented outcomes can be reproduced. Production providers have no such endpoint.
"""

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
import uuid

SETTLED = {"COMPLETED", "CONFIRMED_NOT_APPLIED", "DUPLICATE_DETECTED", "CANCELLED", "MANUAL_REVIEW"}
PROVIDERS = {"success": "native", "lost_response": "plain", "unknown": "opaque"}


class APIError(Exception):
    def __init__(self, status, message):
        super().__init__("HTTP %d: %s" % (status, message))
        self.status = status


def call(base, token, method, path, body=None, timeout=10):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(
        base.rstrip("/") + path,
        data=data,
        method=method,
        headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            raw = response.read()
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as error:
        try:
            message = json.loads(error.read()).get("error", "")
        except ValueError:
            message = ""
        raise APIError(error.code, message)


def wait(base, token, operation_id, budget_seconds=120):
    """Poll until the operation is settled. Transport errors are retried because
    reading state is safe; the operation itself is never re-sent from here."""
    deadline = time.time() + budget_seconds
    last = None
    while time.time() < deadline:
        try:
            last = call(base, token, "GET", "/v1/operations/" + operation_id)
            if last["state"] in SETTLED:
                return last
        except (urllib.error.URLError, OSError):
            pass
        time.sleep(0.25)
    raise TimeoutError("operation still %s; it continues server-side" % (last or {}).get("state"))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--case", choices=sorted(PROVIDERS), default="success")
    parser.add_argument("--run", default=str(uuid.uuid4()), help="workflow run ID; reuse it to retry the same logical request")
    args = parser.parse_args()

    api = os.environ.get("AR_API_URL", "http://127.0.0.1:8091")
    token = os.environ["AR_API_TOKEN"]
    provider = PROVIDERS[args.case]
    key = "support-ticket-104-failed-payment-" + args.run

    if args.case != "success":
        lab = os.environ.get("AR_TICKET_URL", "http://127.0.0.1:8092")
        call(lab, os.environ["AR_TICKET_TOKEN"], "POST", "/__faults",
             {"provider": provider, "correlation_id": key, "mode": "lost_response", "remaining": 1, "delay_ms": 0})

    request = {
        "workflow_id": "support-agent-python",
        "idempotency_key": key,
        "provider": provider,
        "operation_type": "ticket.create",
        "correlation_id": key,
        "payload": {
            "customer_reference": "104",
            "title": "Failed payment",
            "body": "Customer 104 reports that a payment failed. Synthetic example data.",
        },
        "verification_policy": {"max_checks": 2 if args.case == "unknown" else 6},
    }
    try:
        operation = call(api, token, "POST", "/v1/operations", request)
    except APIError as error:
        if error.status == 409:
            sys.exit("this run ID was already used for a different request")
        raise
    print("registered operation %s (state %s); registration is not execution" % (operation["id"], operation["state"]))

    final = wait(api, token, operation["id"])
    observations = call(api, token, "GET", "/v1/operations/%s/observations" % operation["id"])
    if final["state"] == "COMPLETED":
        entities = observations[-1]["evidence"]["entities"]
        ticket = entities[0]["id"] if len(entities) == 1 else "unknown"
        print("ticket %s created and independently verified after %d dispatch attempt(s)" % (ticket, final["attempts"]))
    elif final["state"] == "MANUAL_REVIEW":
        print("outcome could not be verified after %d check(s); escalated for human review - do not retry" % final["verification_calls"])
    else:
        print("operation settled as %s" % final["state"])
    print(json.dumps({"operation_id": final["id"], "state": final["state"], "attempts": final["attempts"]}))


if __name__ == "__main__":
    main()
