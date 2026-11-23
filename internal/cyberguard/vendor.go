package cyberguard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"time"
)

// NormalizeVendor accepts an exported alert, never an instruction to execute.
// No raw payload is forwarded into model context. Preserve source identifiers
// as JSON numbers/strings rather than converting through float64.
func NormalizeVendor(vendor string, raw []byte, received time.Time) (ObservationInput, error) {
	if len(raw) > 32<<10 || !Has([]string{"crowdsec", "wazuh", "suricata"}, vendor) {
		return ObservationInput{}, ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var row map[string]any
	if err := decoder.Decode(&row); err != nil {
		return ObservationInput{}, ErrInvalid
	}
	if decoder.Decode(new(any)) != io.EOF {
		return ObservationInput{}, ErrInvalid
	}
	str := func(v any) string {
		switch x := v.(type) {
		case string:
			return x
		case json.Number:
			return string(x)
		default:
			return ""
		}
	}
	o := ObservationInput{SourceID: str(row["id"]), Kind: "vendor.alert", OccurredAt: received, Severity: "medium", Attributes: map[string]string{"vendor": vendor, "payload_hash": Digest(json.RawMessage(raw))}}
	sourceTimestamp := str(row["timestamp"])
	sourceField := "timestamp"
	if sourceTimestamp == "" {
		sourceField = "created_at"
		sourceTimestamp = str(row[sourceField])
	}
	if sourceTimestamp == "" {
		sourceField = "start_at"
		sourceTimestamp = str(row[sourceField])
	}
	o.Attributes["timestamp_basis"] = "received_time; source occurrence time unavailable"
	if v := sourceTimestamp; v != "" {
		o.Attributes["timestamp_basis"] = "source:" + sourceField
		parsed, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			parsed, err = time.Parse("2006-01-02T15:04:05.999999999-0700", v)
		}
		if err != nil {
			return o, fmt.Errorf("%w: timestamp", ErrInvalid)
		}
		o.OccurredAt = parsed
	}
	for _, key := range []string{"src_ip", "dest_ip"} {
		if address, e := netip.ParseAddr(str(row[key])); e == nil {
			o.Attributes[key] = address.Unmap().String()
		}
	}
	switch vendor {
	case "suricata":
		if str(row["event_type"]) != "alert" {
			return o, ErrInvalid
		}
		o.Kind = "network.alert"
		o.SourceID = str(row["flow_id"]) + ":" + str(row["timestamp"]) + ":" + Digest(row)[0:12]
		if alert, ok := row["alert"].(map[string]any); ok {
			o.Summary = str(alert["signature"])
			o.Attributes["signature_id"] = str(alert["signature_id"])
		}
	case "wazuh":
		if rule, ok := row["rule"].(map[string]any); ok {
			o.Summary = str(rule["description"])
			o.Attributes["rule_id"] = str(rule["id"])
			if level, ok := rule["level"].(json.Number); ok {
				n, _ := level.Int64()
				if n >= 12 {
					o.Severity = "high"
				}
			}
		}
	case "crowdsec":
		o.Summary = str(row["scenario"])
		if o.Summary == "" {
			o.Summary = str(row["message"])
		}
	}
	if o.SourceID == "" {
		o.SourceID = Digest(row)
	}
	if o.Summary == "" {
		o.Summary = vendor + " exported alert"
	}
	if len(o.Summary) > 2000 {
		o.Summary = o.Summary[:2000]
	}
	o.Summary = strings.ToValidUTF8(o.Summary, "")
	return o, o.Validate(received)
}
