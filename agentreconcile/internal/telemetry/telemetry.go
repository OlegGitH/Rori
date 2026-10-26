package telemetry

import (
	"agentreconcile/internal/postgres"
	"context"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	prom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"net/http"
	"os"
	"time"
)

type Instruments struct {
	Handler  http.Handler
	Requests metric.Int64Counter
	Latency  metric.Float64Histogram
	Close    func(context.Context) error
}

// New sets up metrics and tracing. With a store, it also exports gauges derived
// from the journal; only the API process passes one, so worker and API
// scrapes never double-count journal state.
func New(ctx context.Context, store *postgres.Store) (*Instruments, error) {
	registry := prometheus.NewRegistry()
	exporter, e := prom.New(prom.WithRegisterer(registry))
	if e != nil {
		return nil, e
	}
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter))
	meter := mp.Meter("agentreconcile")
	requests, e := meter.Int64Counter("agentreconcile_provider_requests")
	if e != nil {
		return nil, e
	}
	latency, e := meter.Float64Histogram("agentreconcile_reconciliation_duration", metric.WithUnit("s"))
	if e != nil {
		return nil, e
	}
	if store != nil {
		if e = journalGauges(meter, store); e != nil {
			return nil, e
		}
	}
	options := []sdktrace.TracerProviderOption{}
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		exp, e := otlptracehttp.New(ctx)
		if e != nil {
			return nil, e
		}
		options = append(options, sdktrace.WithBatcher(exp))
	}
	tp := sdktrace.NewTracerProvider(options...)
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return &Instruments{Handler: promhttp.HandlerFor(registry, promhttp.HandlerOpts{}), Requests: requests, Latency: latency, Close: func(ctx context.Context) error {
		e := mp.Shutdown(ctx)
		other := tp.Shutdown(ctx)
		if e != nil {
			return e
		}
		return other
	}}, nil
}
func journalGauges(meter metric.Meter, store *postgres.Store) error {
	accepted, _ := meter.Int64ObservableCounter("agentreconcile_operations")
	unknown, _ := meter.Int64ObservableGauge("agentreconcile_unknown_outcomes")
	duplicates, _ := meter.Int64ObservableCounter("agentreconcile_duplicates_detected")
	manual, _ := meter.Int64ObservableGauge("agentreconcile_manual_review_pending")
	// decisions counts reconciliation decisions by action. Actions come from a
	// fixed vocabulary, so the label stays bounded. recheck_later and
	// manual_review are the cases where an automatic retry was withheld.
	decisions, _ := meter.Int64ObservableCounter("agentreconcile_reconciliation_decisions")
	_, e := meter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var all, u, d, m int64
		e := store.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE state='UNKNOWN'),count(*) FILTER(WHERE state='DUPLICATE_DETECTED'),count(*) FILTER(WHERE state='MANUAL_REVIEW') FROM operations`).Scan(&all, &u, &d, &m)
		if e != nil {
			return e
		}
		observer.ObserveInt64(accepted, all)
		observer.ObserveInt64(unknown, u)
		observer.ObserveInt64(duplicates, d)
		observer.ObserveInt64(manual, m)
		rows, e := store.Pool.Query(ctx, `SELECT action,count(*) FROM reconciliation_decisions GROUP BY action ORDER BY action LIMIT 64`)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var action string
			var n int64
			if e = rows.Scan(&action, &n); e != nil {
				return e
			}
			observer.ObserveInt64(decisions, n, metric.WithAttributes(attribute.String("action", action)))
		}
		return rows.Err()
	}, accepted, unknown, duplicates, manual, decisions)
	return e
}
