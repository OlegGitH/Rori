package state

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"paro/internal/science"
)

// RunScienceMeasurement runs a finite, owned-process experiment. A repeated
// delivery reuses the saved artifact. If the API dies before commit, the bounded
// local experiment may run again; it cannot duplicate business-side effects.
func (s *Store) RunScienceMeasurement(ctx context.Context, project, id string, in ScienceFixtureInput, execute func(context.Context) (science.EmpiricalResult, error)) (ScienceRecord, error) {
	var out ScienceRecord
	if in.Key == "" || len(in.Key) > 100 || in.Version < 1 || in.Failure != "" {
		return out, ErrInvalid
	}
	hash := alienHash(struct {
		ID    string
		Input ScienceFixtureInput
	}{id, in})
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, OrganizationID(ctx)+":"+project+":"+in.Key); e != nil {
			return e
		}
		old, found, e := scienceDelivery(ctx, tx, project, in.Key, hash)
		if e != nil {
			return e
		}
		if found {
			out = old
			return nil
		}
		protocol, e := scienceGet(ctx, tx, project, id, true)
		if e != nil {
			return e
		}
		if protocol.Kind != "experiment" || protocol.ArchivedAt != nil {
			return ErrNotFound
		}
		if protocol.Version != in.Version {
			return ErrConflict
		}
		if science.Text(protocol.Data, "mode") == "confirmatory" && protocol.MethodLockedAt == nil {
			return fmt.Errorf("%w: lock confirmatory protocol before measuring", ErrConflict)
		}
		if science.Text(protocol.Data, "fixture") != "" {
			return fmt.Errorf("%w: create a non-fixture protocol for measured execution", ErrInvalid)
		}
		measured, e := execute(ctx)
		if e != nil {
			return e
		}
		if measured.Suite != science.EmpiricalSuite || len(measured.BinarySHA256) != 64 || len(measured.Trials) != 4 || measured.Hash != science.EmpiricalHash(measured) {
			return ErrInvalid
		}
		for _, trial := range measured.Trials {
			if trial.LatencyMS == nil || trial.TokenCount != 0 {
				return ErrInvalid
			}
		}
		runData := map[string]any{"experiment": id, "protocol_hash": science.Hash(protocol.Data), "protocol_version": protocol.Version, "protocol_snapshot": protocol.Data, "execution_kind": "measured_process", "suite": measured.Suite, "environment": measured.Environment, "summary": measured.Limitations, "trial_count": len(measured.Trials), "artifact_hash": measured.Hash, "measurement_manifest": map[string]any{"binary_sha256": measured.BinarySHA256, "started_at": measured.StartedAt, "completed_at": measured.CompletedAt, "limitations": measured.Limitations}}
		out, e = measuredRecord(ctx, tx, project, "experiment_run", "Measured process crash/restart · "+protocol.Ref, "completed", in.Key, hash, runData)
		if e != nil {
			return e
		}
		for i, trial := range measured.Trials {
			if _, e = tx.Exec(ctx, `INSERT INTO science_trials(id,project_id,run_id,ordinal,data) VALUES($1,$2,$3,$4,$5)`, uuid.NewString(), project, out.ID, i, jsonBytes(trial)); e != nil {
				return e
			}
		}
		_, e = measuredRecord(ctx, tx, project, "result", "Observed checkpoint behavior · "+protocol.Ref, "draft", in.Key+":result", hash, map[string]any{"study": protocol.Data["study"], "run": out.ID, "headline": "Four local processes were terminated at acknowledged boundaries and restarted", "primary_metric": "Observed local file effects after child-process restart", "limitations": measured.Limitations, "does_not_prove": "Does not validate production agents, Temporal, power-loss durability or scientific generalization. Inspect actual trial outcomes; the volatile baseline may duplicate an effect.", "effect_size": "Read observed effect counts from the saved trials; no extrapolation.", "statistical_test": "None; four selected conditions are descriptive measurements."})
		return e
	})
	return out, normalize(e)
}
func measuredRecord(ctx context.Context, tx pgx.Tx, project, kind, title, status, key, hash string, data map[string]any) (ScienceRecord, error) {
	id := uuid.NewString()
	_, e := tx.Exec(ctx, `INSERT INTO science_records(id,project_id,kind,title,status,data,origin,actor) VALUES($1,$2,$3,$4,$5,$6,'import',$7)`, id, project, kind, title, status, jsonBytes(data), auditActor(ctx, "user"))
	if e != nil {
		return ScienceRecord{}, e
	}
	record, e := scienceGet(ctx, tx, project, id, false)
	if e != nil {
		return record, e
	}
	e = scienceJournal(ctx, tx, record, key, hash, "science.measurement.recorded")
	return record, e
}
func (s *Store) VerifyScienceMeasurement(ctx context.Context, project, id string) (map[string]any, error) {
	run, e := s.ScienceRecord(ctx, project, id)
	if e != nil {
		return nil, e
	}
	if science.Text(run.Data, "execution_kind") != "measured_process" {
		return nil, ErrInvalid
	}
	raw, e := s.ScienceTrials(ctx, project, id)
	if e != nil {
		return nil, e
	}
	var manifest struct {
		BinarySHA256 string          `json:"binary_sha256"`
		StartedAt    json.RawMessage `json:"started_at"`
		CompletedAt  json.RawMessage `json:"completed_at"`
		Limitations  string          `json:"limitations"`
	}
	b, _ := json.Marshal(run.Data["measurement_manifest"])
	if e = json.Unmarshal(b, &manifest); e != nil {
		return nil, e
	}
	out := science.EmpiricalResult{BinarySHA256: manifest.BinarySHA256, Suite: science.Text(run.Data, "suite"), Environment: science.Text(run.Data, "environment"), Limitations: manifest.Limitations, Trials: []science.Trial{}}
	if json.Unmarshal(manifest.StartedAt, &out.StartedAt) != nil || json.Unmarshal(manifest.CompletedAt, &out.CompletedAt) != nil {
		return nil, ErrInvalid
	}
	for _, r := range raw {
		var trial struct {
			Data science.Trial `json:"data"`
		}
		if e = json.Unmarshal(r, &trial); e != nil {
			return nil, e
		}
		out.Trials = append(out.Trials, trial.Data)
	}
	hash := science.EmpiricalHash(out)
	return map[string]any{"matches": hash == science.Text(run.Data, "artifact_hash"), "original_hash": science.Text(run.Data, "artifact_hash"), "stored_trials_hash": hash, "trial_count": len(out.Trials), "verification_kind": "saved measurement integrity; no experiment rerun", "limitations": science.EmpiricalLimitations}, nil
}
