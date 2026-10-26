#!/usr/bin/env bash
# Demonstrates the lab's fault controls against a running mock ticket service.
# Usage: AR_TICKET_TOKEN=... ./faults.sh [base-url]
set -euo pipefail
base="${1:-http://127.0.0.1:8092}"
auth=(-H "Authorization: Bearer ${AR_TICKET_TOKEN:?set AR_TICKET_TOKEN}" -H "Content-Type: application/json")
ref="$(python3 -c 'import uuid; print(uuid.uuid4())')"
corr="faults-$ref"
ticket() { printf '{"external_reference":"%s","attempt_id":"%s","correlation_id":"%s","payload":{"customer_reference":"104","title":"Synthetic","body":"Lab only"}}' "$ref" "$(python3 -c 'import uuid; print(uuid.uuid4())')" "$corr"; }

echo "1. lost_response: the ticket is committed, then the connection closes"
curl -s "${auth[@]}" -X POST "$base/__faults" -d "{\"provider\":\"plain\",\"correlation_id\":\"$corr\",\"mode\":\"lost_response\",\"remaining\":1,\"delay_ms\":0}" >/dev/null
curl -s "${auth[@]}" -X POST "$base/plain/tickets" -d "$(ticket)" || echo "   (curl saw no response, as intended)"
echo "   ground truth: $(curl -s "${auth[@]}" "$base/__entities?external_reference=$ref")"

echo "2. search by external reference (plain supports lookup)"
curl -s "${auth[@]}" "$base/plain/tickets?external_reference=$ref"

echo "3. opaque provider refuses lookup"
curl -s "${auth[@]}" "$base/opaque/tickets?external_reference=$ref"

echo "4. rate_limit: 429 with Retry-After, recorded as not applied"
curl -s "${auth[@]}" -X POST "$base/__faults" -d "{\"provider\":\"native\",\"correlation_id\":\"$corr\",\"mode\":\"rate_limit\",\"remaining\":1,\"delay_ms\":0}" >/dev/null
curl -s -i "${auth[@]}" -X POST "$base/native/tickets" -d "$(ticket)" | grep -iE '^(HTTP|retry-after)'
