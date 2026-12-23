package state

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/OlegGitH/Rori/internal/device"
	"github.com/jackc/pgx/v5"
)

func (s *Store) RegisterDevice(ctx context.Context, in RegisterDeviceInput) (json.RawMessage, error) {
	capabilities, err := device.ValidCapabilities(in.Capabilities)
	if err != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 128 || len(in.Hostname) > 255 || strings.TrimSpace(in.Platform) == "" || len(in.Platform) > 64 || strings.TrimSpace(in.Version) == "" || len(in.Version) > 64 {
		return nil, ErrInvalid
	}
	public, err := base64.RawStdEncoding.DecodeString(in.PublicKey)
	if err != nil || len(public) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: public_key must be raw-base64 Ed25519", ErrInvalid)
	}
	id := ID()
	fingerprint := device.Fingerprint(ed25519.PublicKey(public))
	err = s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO devices(id,name,hostname,platform,version,capabilities,public_key,key_fingerprint,task_queue,owner_id,connection_mode)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'https_pull')`, id, strings.TrimSpace(in.Name), strings.TrimSpace(in.Hostname), strings.TrimSpace(in.Platform), strings.TrimSpace(in.Version), jsonBytes(capabilities), public, fingerprint, device.Queue(id), actorUserID(ctx))
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "device.registered", id, map[string]any{"fingerprint": fingerprint, "capabilities": capabilities})
	})
	if err != nil {
		return nil, err
	}
	return s.DeviceRecord(ctx, id)
}

func (s *Store) UpdateDeviceStatus(ctx context.Context, id, status string) (json.RawMessage, error) {
	if status != "active" && status != "suspended" && status != "revoked" {
		return nil, ErrInvalid
	}
	canonical, err := s.resolve(ctx, "devices", id)
	if err != nil {
		return nil, err
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var previous string
		if err := tx.QueryRow(ctx, "SELECT status FROM devices WHERE id=$1 FOR UPDATE", canonical).Scan(&previous); err != nil {
			return err
		}
		if previous == "revoked" && status != "revoked" {
			return fmt.Errorf("%w: revoked device identity is terminal", ErrConflict)
		}
		if previous == status {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE devices SET status=$2,updated_at=now() WHERE id=$1", canonical, status); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "device."+status, canonical, map[string]any{})
	})
	if err != nil {
		return nil, err
	}
	return s.DeviceRecord(ctx, canonical)
}

func (s *Store) DevicePublicKey(ctx context.Context, id string) (ed25519.PublicKey, string, string, error) {
	var public []byte
	var status, organizationID string
	err := s.Pool.QueryRow(ctx, "SELECT organization_id,public_key,device_status FROM jarvis_device_identity($1)", id).Scan(&organizationID, &public, &status)
	if err != nil {
		return nil, "", "", normalize(err)
	}
	return ed25519.PublicKey(public), status, organizationID, nil
}

func (s *Store) HeartbeatDevice(ctx context.Context, id, nonce, version string) (json.RawMessage, error) {
	if len(version) > 64 {
		return nil, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM devices WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
			return err
		}
		if status != "active" {
			return fmt.Errorf("%w: device is %s", ErrConflict, status)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO device_auth_nonces(device_id,nonce) VALUES($1,$2)", id, nonce); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE devices SET last_seen_at=now(),version=COALESCE(NULLIF($2,''),version),updated_at=now() WHERE id=$1", id, strings.TrimSpace(version)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM device_auth_nonces WHERE created_at < now()-interval '10 minutes'"); err != nil {
			return err
		}
		return event(ctx, tx, "", "device:"+id, "device.heartbeat", id, map[string]any{"version": version})
	})
	if err != nil {
		return nil, err
	}
	return s.DeviceRecord(ctx, id)
}

// ClaimDeviceJob leases one durable job to an authenticated HTTPS-pull agent.
// An expired lease may be delivered again after an agent crash; signed receipts
// make completion idempotent.
func (s *Store) ClaimDeviceJob(ctx context.Context, deviceID, nonce string) (device.JobSpec, error) {
	var spec device.JobSpec
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var status, mode string
		if err := tx.QueryRow(ctx, "SELECT status,connection_mode FROM devices WHERE id=$1 FOR UPDATE", deviceID).Scan(&status, &mode); err != nil {
			return err
		}
		if status != "active" || mode != "https_pull" {
			return fmt.Errorf("%w: device is not an active HTTPS agent", ErrConflict)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO device_auth_nonces(device_id,nonce) VALUES($1,$2)", deviceID, nonce); err != nil {
			return err
		}
		var jobStatus string
		err := tx.QueryRow(ctx, `SELECT device_jobs.id,device_jobs.device_id,devices.task_queue,device_jobs.action,device_jobs.input,device_jobs.timeout_seconds,device_jobs.status
		 FROM device_jobs JOIN devices ON devices.id=device_jobs.device_id
		 WHERE device_jobs.device_id=$1 AND device_jobs.status IN ('dispatched','running')
		   AND (lease_until IS NULL OR lease_until < now())
		 ORDER BY CASE WHEN device_jobs.status='running' THEN 0 ELSE 1 END, device_jobs.created_at
		 FOR UPDATE OF device_jobs SKIP LOCKED LIMIT 1`, deviceID).
			Scan(&spec.JobID, &spec.DeviceID, &spec.TaskQueue, &spec.Action, &spec.Input, &spec.TimeoutSeconds, &jobStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err = tx.Exec(ctx, "UPDATE devices SET last_seen_at=now(),updated_at=now() WHERE id=$1", deviceID); err != nil {
				return err
			}
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		encoded, err := json.Marshal(spec)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE device_jobs SET lease_until=now()+interval '20 seconds',delivery_attempts=delivery_attempts+1,updated_at=now() WHERE id=$1", spec.JobID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE devices SET last_seen_at=now(),last_transfer_at=now(),bytes_to_device=bytes_to_device+$2,updated_at=now() WHERE id=$1", deviceID, len(encoded)); err != nil {
			return err
		}
		return event(ctx, tx, "", "device:"+deviceID, "device_job.delivered", spec.JobID, map[string]any{"attempt": jobStatus})
	})
	return spec, err
}

func (s *Store) RenewDeviceJobLease(ctx context.Context, id, deviceID, nonce string) (device.LeaseControl, error) {
	var control device.LeaseControl
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM device_jobs WHERE id=$1 AND device_id=$2 FOR UPDATE", id, deviceID).Scan(&status); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO device_auth_nonces(device_id,nonce) VALUES($1,$2)", deviceID, nonce); err != nil {
			return err
		}
		control.Cancel = status == "cancel_requested" || status == "canceled"
		if status == "completed" || status == "failed" {
			return fmt.Errorf("%w: device job is terminal", ErrConflict)
		}
		if !control.Cancel {
			if _, err := tx.Exec(ctx, "UPDATE device_jobs SET lease_until=now()+interval '20 seconds',updated_at=now() WHERE id=$1", id); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "UPDATE devices SET last_seen_at=now(),updated_at=now() WHERE id=$1", deviceID)
		return err
	})
	return control, err
}

func (s *Store) RecordDeviceTransfer(ctx context.Context, deviceID, nonce string, bytesFrom int) error {
	if bytesFrom < 0 || bytesFrom > 2<<20 {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO device_auth_nonces(device_id,nonce) VALUES($1,$2)", deviceID, nonce); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE devices SET last_seen_at=now(),last_transfer_at=now(),bytes_from_device=bytes_from_device+$2,updated_at=now() WHERE id=$1", deviceID, bytesFrom)
		return err
	})
}

func (s *Store) SubmitDeviceJob(ctx context.Context, in DeviceJobInput) (DeviceJob, error) {
	var result DeviceJob
	if _, err := validateDeviceJobInput(&in); err != nil {
		return result, err
	}
	if in.Action == "command.run" {
		return result, ErrApprovalRequired
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		created, err := s.createDeviceJobTx(ctx, tx, in)
		result = created
		return err
	})
	if err != nil {
		return result, err
	}
	return s.DeviceJob(ctx, result.ID)
}

func (s *Store) createDeviceJobTx(ctx context.Context, tx pgx.Tx, in DeviceJobInput) (DeviceJob, error) {
	var result DeviceJob
	capability, err := validateDeviceJobInput(&in)
	if err != nil {
		return result, err
	}
	hash := sha256.Sum256(jsonBytes(in))
	fingerprint := hex.EncodeToString(hash[:])
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,2))", in.Key); err != nil {
		return result, err
	}
	var existingHash string
	if err = tx.QueryRow(ctx, "SELECT id,request_hash FROM device_jobs WHERE idempotency_key=$1", in.Key).Scan(&result.ID, &existingHash); err == nil {
		if existingHash != fingerprint {
			return result, &Conflict{Message: "idempotency key was used for different device work"}
		}
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	var deviceID, status string
	var capabilities []byte
	if err = tx.QueryRow(ctx, "SELECT id,status,capabilities FROM devices WHERE id=$1 OR ref=$1 FOR UPDATE", in.DeviceID).Scan(&deviceID, &status, &capabilities); err != nil {
		return result, err
	}
	if status != "active" {
		return result, fmt.Errorf("%w: device is %s", ErrConflict, status)
	}
	var allowed []string
	if err = json.Unmarshal(capabilities, &allowed); err != nil {
		return result, err
	}
	found := false
	for _, item := range allowed {
		found = found || item == capability
	}
	if !found {
		return result, fmt.Errorf("%w: device lacks %s", ErrConflict, capability)
	}
	in.DeviceID = deviceID
	if in.ProjectID != "" {
		if err = tx.QueryRow(ctx, "SELECT id FROM projects WHERE id=$1 OR ref=$1", in.ProjectID).Scan(&in.ProjectID); err != nil {
			return result, err
		}
	}
	if in.ObjectiveID != "" {
		var projectID *string
		if err = tx.QueryRow(ctx, "SELECT id,project_id FROM objectives WHERE id=$1 OR ref=$1", in.ObjectiveID).Scan(&in.ObjectiveID, &projectID); err != nil {
			return result, err
		}
		if projectID != nil {
			if in.ProjectID != "" && in.ProjectID != *projectID {
				return result, fmt.Errorf("%w: objective belongs to another project", ErrInvalid)
			}
			in.ProjectID = *projectID
		}
	}
	result.ID = ID()
	workflowID := "jarvis/device-job/" + result.ID
	_, err = tx.Exec(ctx, `INSERT INTO device_jobs(id,device_id,project_id,objective_id,action,required_capability,input,status,timeout_seconds,idempotency_key,request_hash,workflow_id,workflow_name)
	 VALUES($1,$2,$3,$4,$5,$6,$7,'queued',$8,$9,$10,$11,'DeviceJobHTTPV2')`, result.ID, deviceID, nullable(in.ProjectID), nullable(in.ObjectiveID), in.Action, capability, in.Input, in.TimeoutSeconds, in.Key, fingerprint, workflowID)
	if err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO device_outbox(job_id,command) VALUES($1,'start')", result.ID); err != nil {
		return result, err
	}
	return result, event(ctx, tx, "", "user", "device_job.created", result.ID, map[string]any{"device_id": deviceID, "action": in.Action, "workflow_id": workflowID})
}

func (s *Store) DeviceJob(ctx context.Context, id string) (DeviceJob, error) {
	var result DeviceJob
	var encoded []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT to_jsonb(j) FROM device_jobs j WHERE id=$1 OR ref=$1", id).Scan(&encoded)
	})
	if err != nil {
		return result, normalize(err)
	}
	if err = json.Unmarshal(encoded, &result); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Store) PrepareDeviceJob(ctx context.Context, id string) (device.JobSpec, error) {
	var spec device.JobSpec
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var status, deviceStatus string
		err := tx.QueryRow(ctx, `SELECT j.status,j.device_id,j.action,j.input,j.timeout_seconds,d.task_queue,d.status
		 FROM device_jobs j JOIN devices d ON d.id=j.device_id WHERE j.id=$1 FOR UPDATE OF j,d`, id).
			Scan(&status, &spec.DeviceID, &spec.Action, &spec.Input, &spec.TimeoutSeconds, &spec.TaskQueue, &deviceStatus)
		if err != nil {
			return err
		}
		spec.JobID = id
		if status == "cancel_requested" || status == "canceled" {
			return ErrCanceled
		}
		if status == "completed" || status == "failed" {
			return fmt.Errorf("%w: device job is terminal", ErrConflict)
		}
		if deviceStatus != "active" {
			return fmt.Errorf("%w: device is %s", ErrConflict, deviceStatus)
		}
		if status == "queued" {
			if _, err = tx.Exec(ctx, "UPDATE device_jobs SET status='dispatched',updated_at=now() WHERE id=$1", id); err != nil {
				return err
			}
			return event(ctx, tx, "", "worker", "device_job.dispatched", id, map[string]any{"device_id": spec.DeviceID, "task_queue": spec.TaskQueue})
		}
		return nil
	})
	return spec, err
}

func (s *Store) MarkDeviceJobRunning(ctx context.Context, id, deviceID, nonce string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM device_jobs WHERE id=$1 AND device_id=$2 FOR UPDATE", id, deviceID).Scan(&status); err != nil {
			return err
		}
		if status == "cancel_requested" || status == "canceled" {
			return ErrCanceled
		}
		if status == "completed" || status == "failed" {
			return fmt.Errorf("%w: device job is terminal", ErrConflict)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO device_auth_nonces(device_id,nonce) VALUES($1,$2)", deviceID, nonce); err != nil {
			return err
		}
		if status == "running" {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE device_jobs SET status='running',started_at=COALESCE(started_at,now()),lease_until=now()+interval '20 seconds',updated_at=now() WHERE id=$1", id); err != nil {
			return err
		}
		return event(ctx, tx, "", "worker", "device_job.started", id, map[string]any{})
	})
}

func (s *Store) CompleteDeviceJob(ctx context.Context, receipt device.SignedReceipt) error {
	var claimed device.ReceiptPayload
	if err := json.Unmarshal(receipt.Payload, &claimed); err != nil || claimed.JobID == "" {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var job DeviceJob
		var public []byte
		var fingerprint string
		err := tx.QueryRow(ctx, `SELECT j.id,j.device_id,j.action,j.status,d.public_key,d.key_fingerprint
		 FROM device_jobs j JOIN devices d ON d.id=j.device_id WHERE j.id=$1 FOR UPDATE OF j`, claimed.JobID).
			Scan(&job.ID, &job.DeviceID, &job.Action, &job.Status, &public, &fingerprint)
		if err != nil {
			return err
		}
		payload, verifyErr := device.Verify(ed25519.PublicKey(public), receipt)
		if verifyErr != nil || payload.JobID != job.ID || payload.DeviceID != job.DeviceID || payload.Action != job.Action || (payload.Status != "completed" && payload.Status != "failed") {
			reason := "device receipt failed identity or signature verification"
			if _, updateErr := tx.Exec(ctx, "UPDATE device_jobs SET status='failed',error=$2,finished_at=now(),updated_at=now() WHERE id=$1 AND status NOT IN ('completed','failed','canceled')", job.ID, reason); updateErr != nil {
				return updateErr
			}
			return event(ctx, tx, "", "worker", "device_receipt.rejected", job.ID, map[string]any{"error": reason})
		}
		if job.Status == "completed" || job.Status == "failed" || job.Status == "canceled" {
			return nil
		}
		if job.Status == "cancel_requested" {
			payload.Status, payload.Output, payload.Error = "canceled", nil, "canceled by user"
		}
		receiptID := ID()
		if _, err = tx.Exec(ctx, `INSERT INTO device_receipts(id,job_id,device_id,payload,payload_hash,signature,key_fingerprint)
		 VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(job_id) DO NOTHING`, receiptID, job.ID, job.DeviceID, receipt.Payload, device.PayloadHash(receipt.Payload), receipt.Signature, fingerprint); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE device_jobs SET status=$2,output=$3,error=$4,started_at=COALESCE(started_at,$5),finished_at=$6,updated_at=now() WHERE id=$1", job.ID, payload.Status, payload.Output, payload.Error, payload.StartedAt, payload.EndedAt); err != nil {
			return err
		}
		if err = event(ctx, tx, "", "device:"+job.DeviceID, "device_receipt.verified", receiptID, map[string]any{"job_id": job.ID, "payload_hash": device.PayloadHash(receipt.Payload), "fingerprint": fingerprint}); err != nil {
			return err
		}
		return event(ctx, tx, "", "worker", "device_job."+payload.Status, job.ID, map[string]any{"receipt_id": receiptID, "error": payload.Error})
	})
}

func (s *Store) FailDeviceJob(ctx context.Context, id, status, reason string) error {
	if status != "failed" && status != "canceled" {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var old string
		if err := tx.QueryRow(ctx, "SELECT status FROM device_jobs WHERE id=$1 FOR UPDATE", id).Scan(&old); err != nil {
			return err
		}
		if old == "completed" || old == "failed" || old == "canceled" {
			return nil
		}
		if old == "cancel_requested" {
			status = "canceled"
		}
		if _, err := tx.Exec(ctx, "UPDATE device_jobs SET status=$2,error=$3,finished_at=now(),updated_at=now() WHERE id=$1", id, status, reason); err != nil {
			return err
		}
		return event(ctx, tx, "", "worker", "device_job."+status, id, map[string]any{"error": reason})
	})
}

func (s *Store) CancelDeviceJob(ctx context.Context, id string) error {
	canonical, err := s.resolve(ctx, "device_jobs", id)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM device_jobs WHERE id=$1 FOR UPDATE", canonical).Scan(&status); err != nil {
			return err
		}
		if status == "completed" || status == "failed" || status == "canceled" || status == "cancel_requested" {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE device_jobs SET status='cancel_requested',updated_at=now() WHERE id=$1", canonical); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO device_outbox(job_id,command) VALUES($1,'cancel') ON CONFLICT DO NOTHING", canonical); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "device_job.cancel_requested", canonical, map[string]any{})
	})
}

type DeviceCommand struct {
	ID                                                               int64
	JobID, Command, WorkflowID, WorkflowName, Status, ConnectionMode string
}

func (s *Store) PendingDeviceCommands(ctx context.Context) ([]DeviceCommand, error) {
	result := []DeviceCommand{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT o.id,o.job_id,o.command,j.workflow_id,j.workflow_name,j.status,d.connection_mode
		 FROM device_outbox o JOIN device_jobs j ON j.id=o.job_id JOIN devices d ON d.id=j.device_id
		 WHERE delivered_at IS NULL ORDER BY o.id LIMIT 100`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var command DeviceCommand
			if err = rows.Scan(&command.ID, &command.JobID, &command.Command, &command.WorkflowID, &command.WorkflowName, &command.Status, &command.ConnectionMode); err != nil {
				return err
			}
			result = append(result, command)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Store) DeliverDeviceCommand(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE device_outbox SET delivered_at=now() WHERE id=$1", id)
		return err
	})
}

func (s *Store) ActiveDeviceJobs(ctx context.Context) ([]DeviceJob, error) {
	result := []DeviceJob{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT to_jsonb(j) FROM device_jobs j WHERE status IN ('queued','dispatched','running','cancel_requested') ORDER BY created_at LIMIT 100")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var encoded []byte
			var job DeviceJob
			if err = rows.Scan(&encoded); err != nil {
				return err
			}
			if err = json.Unmarshal(encoded, &job); err != nil {
				return err
			}
			result = append(result, job)
		}
		return rows.Err()
	})
	return result, err
}
