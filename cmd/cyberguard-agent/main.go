// cyberguard-agent connects an explicitly enrolled application/alert source to
// Rori. It installs nothing and requires no provider credentials or root access.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	cg "paro/internal/cyberguard"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

type config struct {
	ProbePath      string `json:"probe_path"`
	APIURL         string `json:"api_url"`
	TokenFile      string `json:"token_file"`
	StateFile      string `json:"state_file"`
	AssetID        string `json:"asset_id"`
	PublicKey      string `json:"public_key"`
	Listen         string `json:"listen"`
	Upstream       string `json:"upstream"`
	TrustedProxies string `json:"trusted_proxies"`
	SourceFile     string `json:"source_file"`
	Target         string `json:"target"`
	ProposalID     string `json:"proposal_id"`
	ProposalHash   string `json:"proposal_hash"`
	Requests       int    `json:"requests"`
	Synthetic      bool   `json:"synthetic"`
	Restore        bool   `json:"restore"`
}
type journal struct {
	CollectorID  string                          `json:"collector_id"`
	Offset       int64                           `json:"offset"`
	Source       string                          `json:"source"`
	Prefix       string                          `json:"prefix"`
	Sequence     int64                           `json:"sequence"`
	Pending      *cg.Batch                       `json:"pending,omitempty"`
	After        int64                           `json:"after"`
	Policies     []cg.EnforcementPolicy          `json:"policies"`
	Reports      map[string]cg.EnforcementReport `json:"reports"`
	Acknowledged map[string]bool                 `json:"acknowledged"`
}

func privateFile(path string) ([]byte, error) {
	info, e := os.Stat(path)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, errors.New("invalid private file")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private files must have mode 0600")
	}
	return os.ReadFile(path)
}
func save(path string, j journal) error {
	if path == "" {
		return errors.New("state_file is required")
	}
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	raw, e := json.Marshal(j)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".cyberguard-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(raw); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}
func run(ctx context.Context, mode, path string, watch bool) error {
	raw, e := privateFile(path)
	if e != nil {
		return e
	}
	var conf config
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&conf); e != nil {
		return errors.New("invalid configuration")
	}
	token, e := privateFile(conf.TokenFile)
	if e != nil {
		return e
	}
	client := cg.ProtocolClient{Origin: conf.APIURL, Token: strings.TrimSpace(string(token))}
	var identity cg.Collector
	if e = client.Call(ctx, "/v1/cyberguard/collector/identity", "GET", nil, &identity); e != nil {
		return e
	}
	if conf.AssetID != identity.AssetID {
		return errors.New("credential belongs to a different asset")
	}
	j := journal{CollectorID: identity.ID, Reports: map[string]cg.EnforcementReport{}, Acknowledged: map[string]bool{}}
	if raw, e = privateFile(conf.StateFile); e == nil {
		if e = json.Unmarshal(raw, &j); e != nil {
			return e
		}
		if j.CollectorID != identity.ID {
			return errors.New("journal belongs to another collector")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	if j.Reports == nil {
		j.Reports = map[string]cg.EnforcementReport{}
	}
	if j.Acknowledged == nil {
		j.Acknowledged = map[string]bool{}
	}
	switch mode {
	case "probe", "collect":
		return runSource(ctx, client, identity, conf, &j, mode, watch)
	case "verify":
		return runVerifier(ctx, client, identity, conf, &j)
	case "gateway":
		return runGateway(ctx, client, identity, conf, &j)
	default:
		return errors.New("mode must be collect, probe, gateway or verify")
	}
}
func runSource(ctx context.Context, client cg.ProtocolClient, identity cg.Collector, conf config, j *journal, mode string, watch bool) error {
	if mode == "probe" && identity.Vendor != "application" {
		return errors.New("application collector required")
	}
	if mode == "collect" && !cg.Has([]string{"application", "crowdsec", "wazuh", "suricata"}, identity.Vendor) {
		return errors.New("application/vendor alert collector required")
	}
	if j.Sequence == 0 && identity.LastSequence > 0 && j.Pending == nil {
		return errors.New("restore the existing journal or enroll a new collector; refusing cursor reset")
	}
	for {
		var e error
		if mode == "probe" {
			e = probe(ctx, client, identity, conf, j)
		} else {
			e = collect(ctx, client, identity, conf, j)
		}
		if e != nil {
			if !watch || !cg.TemporaryProtocolError(e) {
				return e
			}
			log.Printf("Collector delivery temporarily unavailable; the saved batch and cursor are retained")
		}
		if !watch {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(identity.HeartbeatSeconds) * time.Second):
		}
	}
}
func runVerifier(ctx context.Context, client cg.ProtocolClient, identity cg.Collector, conf config, j *journal) error {
	var e error
	if identity.Vendor != "verifier" {
		return errors.New("independent verifier credential required")
	}
	if _, e = cg.ValidateOrigin(conf.Target); e != nil {
		return e
	}
	operation := "verify"
	if conf.Restore {
		operation = "verify_restored"
	}
	key := conf.ProposalID + "/" + operation
	r, ok := j.Reports[key]
	if !ok {
		if conf.Requests == 0 {
			conf.Requests = 1
		}
		r, e = cg.VerifyTarget(ctx, conf.Target, cg.EnforcementReport{ProposalID: conf.ProposalID, Hash: conf.ProposalHash, Operation: operation, Synthetic: conf.Synthetic}, conf.Requests)
		if e != nil {
			return e
		}
		j.Reports[key] = r
		if e = save(conf.StateFile, *j); e != nil {
			return e
		}
	}
	return sendReports(ctx, client, conf, j)
}
func runGateway(ctx context.Context, client cg.ProtocolClient, identity cg.Collector, conf config, j *journal) error {
	if identity.Vendor != "gateway" {
		return errors.New("gateway credential required")
	}
	upstream, e := cg.ValidateOrigin(conf.Upstream)
	if e != nil {
		return e
	}
	trusted, e := cg.ParseTrustedProxies(conf.TrustedProxies)
	if e != nil {
		return e
	}
	g := &cg.Gateway{AssetID: identity.AssetID, PinnedKey: conf.PublicKey, Upstream: upstream, TrustedProxies: trusted}
	if e = syncGateway(ctx, client, conf, j, g); e != nil {
		return e
	}
	if conf.Listen == "" {
		conf.Listen = "127.0.0.1:8095"
	}
	server := &http.Server{Addr: conf.Listen, Handler: g.Handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(stop)
	}()
	for {
		select {
		case e := <-done:
			if errors.Is(e, http.ErrServerClosed) {
				return nil
			}
			return e
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if e = syncGateway(ctx, client, conf, j, g); e != nil {
				log.Printf("Gateway sync unavailable; cached restrictions expire within 60 seconds")
			}
		}
	}
}

func sendReports(ctx context.Context, c cg.ProtocolClient, conf config, j *journal) error {
	for key, r := range j.Reports {
		if j.Acknowledged[key] {
			continue
		}
		var receipt cg.Receipt
		if e := c.Call(ctx, "/v1/cyberguard/collector/receipts", "POST", r, &receipt); e != nil {
			return e
		}
		if !cg.VerifyReceipt(receipt) || receipt.PublicKey != conf.PublicKey {
			return errors.New("receipt signature does not match the pinned key")
		}
		j.Acknowledged[key] = true
		if e := save(conf.StateFile, *j); e != nil {
			return e
		}
	}
	return nil
}
func syncGateway(ctx context.Context, c cg.ProtocolClient, conf config, j *journal, g *cg.Gateway) error {
	var snapshot cg.EnforcementSnapshot
	if e := c.Call(ctx, "/v1/cyberguard/collector/enforcement", "GET", nil, &snapshot); e != nil {
		return e
	}
	if e := g.Load(snapshot); e != nil {
		return e
	}
	current := map[string]bool{}
	add := func(p cg.EnforcementPolicy, op string) {
		key := p.ID + "/" + op
		if _, ok := j.Reports[key]; !ok {
			j.Reports[key] = cg.EnforcementReport{ProposalID: p.ID, Hash: p.Hash, Operation: op, Generation: snapshot.Generation, Outcome: op, ObservedAt: time.Now().UTC().Truncate(time.Microsecond), RequestID: cg.Digest([]string{p.ID, op}), Synthetic: conf.Synthetic}
		}
	}
	for _, p := range snapshot.Policies {
		current[p.ID] = true
		add(p, "loaded")
	}
	for _, p := range j.Policies {
		if !current[p.ID] {
			op := "removed"
			if !time.Now().Before(p.Until) {
				op = "expired"
			}
			add(p, op)
		}
	}
	j.Policies = snapshot.Policies
	if e := save(conf.StateFile, *j); e != nil {
		return e
	}
	return sendReports(ctx, c, conf, j)
}
func collect(ctx context.Context, c cg.ProtocolClient, identity cg.Collector, conf config, j *journal) error {
	if j.Pending == nil {
		if j.Source != "" && j.Source != conf.SourceFile {
			return errors.New("source path changed; restore the original configuration or enroll a new collector")
		}
		f, e := os.Open(conf.SourceFile)
		if e != nil {
			return e
		}
		defer f.Close()
		info, e := f.Stat()
		if e != nil || info.Size() < j.Offset {
			return errors.New("source truncated; retain journal and enroll a collector for the rotated source")
		}
		first := bufio.NewReaderSize(f, 32770)
		prefix, e := first.ReadSlice('\n')
		if e != nil && e != io.EOF {
			return errors.New("source line exceeds 32 KiB")
		}
		hash := ""
		if len(prefix) > 0 && prefix[len(prefix)-1] == '\n' {
			hash = cg.Digest(string(prefix))
		}
		if j.Prefix != "" && j.Prefix != hash {
			return errors.New("source changed; refusing to skip or reset saved context")
		}
		j.Source = conf.SourceFile
		j.Prefix = hash
		if _, e = f.Seek(j.Offset, 0); e != nil {
			return e
		}
		reader := bufio.NewReaderSize(f, 32770)
		events := []cg.ObservationInput{}
		after := j.Offset
		for len(events) < cg.MaxBatchEvents {
			line, e := reader.ReadSlice('\n')
			if e == io.EOF {
				break
			}
			if e != nil || len(line) > 32768 {
				return errors.New("source alert line exceeds 32 KiB")
			}
			var event cg.ObservationInput
			if identity.Vendor == "application" {
				e = json.Unmarshal(line, &event)
			} else {
				event, e = cg.NormalizeVendor(identity.Vendor, line, time.Now())
			}
			if e != nil {
				return errors.New("invalid source alert; saved cursor retained")
			}
			event.Synthetic = conf.Synthetic || event.Synthetic
			event = cg.Sanitize(event)
			if e = event.Validate(time.Now()); e != nil {
				return e
			}
			trial, _ := json.Marshal(append(events, event))
			if len(trial) > 224<<10 {
				break
			}
			events = append(events, event)
			after += int64(len(line))
		}
		batch := cg.Batch{Key: fmt.Sprintf("collector/%s/%d", identity.ID, j.Sequence+1), Sequence: j.Sequence + 1, Events: events}
		j.Pending = &batch
		j.After = after
		if e = save(conf.StateFile, *j); e != nil {
			return e
		}
	}
	var ack cg.Acknowledgement
	if e := c.Call(ctx, "/v1/cyberguard/collector/batches", "POST", j.Pending, &ack); e != nil {
		return e
	}
	if ack.CollectorID != identity.ID || ack.Sequence != j.Pending.Sequence || len(ack.EventIDs) != len(j.Pending.Events) {
		return errors.New("collector acknowledgement mismatch")
	}
	j.Sequence = ack.Sequence
	j.Offset = j.After
	j.Pending = nil
	return save(conf.StateFile, *j)
}
func main() {
	mode := flag.String("mode", "collect", "collect, probe, gateway or verify")
	path := flag.String("config", "", "private JSON configuration file")
	watch := flag.Bool("watch", false, "watch an alert JSONL source; defaults to one acknowledged batch")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if e := run(ctx, *mode, *path, *watch); e != nil && !errors.Is(e, context.Canceled) {
		log.Fatal(e)
	}
	fmt.Println("CyberGuard operation completed")
}

// probe records reachability of an operator-configured origin. It is not a
// vulnerability scan or evidence that the application is protected.
func probe(ctx context.Context, c cg.ProtocolClient, identity cg.Collector, conf config, j *journal) error {
	if j.Pending == nil {
		target, e := cg.ValidateOrigin(conf.Target)
		if e != nil {
			return e
		}
		path := conf.ProbePath
		if path == "" {
			path = "/"
		}
		if !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#\\") || strings.Contains(path, "..") || len(path) > 200 {
			return errors.New("invalid probe path")
		}
		target.Path = path
		request, e := http.NewRequestWithContext(ctx, "GET", target.String(), nil)
		if e != nil {
			return e
		}
		client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		started := time.Now().UTC()
		response, e := client.Do(request)
		status := "unavailable"
		severity := "medium"
		if e == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 65536))
			response.Body.Close()
			status = fmt.Sprint(response.StatusCode)
			if response.StatusCode >= 200 && response.StatusCode < 400 {
				severity = "info"
			}
		}
		event := cg.ObservationInput{SourceID: fmt.Sprintf("probe/%s/%d", identity.ID, j.Sequence+1), Kind: "source.health", OccurredAt: started, Severity: severity, Summary: "Configured application reachability probe", Attributes: map[string]string{"target": conf.Target, "path": path, "http_status": status, "elapsed_ms": fmt.Sprint(time.Since(started).Milliseconds())}, Synthetic: conf.Synthetic}
		j.Pending = &cg.Batch{Key: event.SourceID, Sequence: j.Sequence + 1, Events: []cg.ObservationInput{event}}
		if e = save(conf.StateFile, *j); e != nil {
			return e
		}
	}
	var ack cg.Acknowledgement
	if e := c.Call(ctx, "/v1/cyberguard/collector/batches", "POST", j.Pending, &ack); e != nil {
		return e
	}
	if ack.CollectorID != identity.ID || ack.Sequence != j.Pending.Sequence || len(ack.EventIDs) != 1 {
		return errors.New("probe acknowledgement mismatch")
	}
	j.Sequence = ack.Sequence
	j.Pending = nil
	return save(conf.StateFile, *j)
}
