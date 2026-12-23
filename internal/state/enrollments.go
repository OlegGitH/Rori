package state

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/device"
	"github.com/jackc/pgx/v5"
)

type CreateDeviceEnrollment struct {
	Name              string   `json:"name"`
	Capabilities      []string `json:"capabilities"`
	Workspace         string   `json:"workspace"`
	ServerURL         string   `json:"server_url"`
	TemporalAddress   string   `json:"temporal_address"`
	TemporalNamespace string   `json:"temporal_namespace"`
	ExpiresMinutes    int      `json:"expires_minutes"`
}

type IssuedDeviceEnrollment struct {
	ID                string    `json:"id"`
	Ref               string    `json:"ref"`
	Name              string    `json:"name"`
	Capabilities      []string  `json:"capabilities"`
	Workspace         string    `json:"workspace"`
	ServerURL         string    `json:"server_url"`
	TemporalAddress   string    `json:"temporal_address"`
	TemporalNamespace string    `json:"temporal_namespace"`
	Status            string    `json:"status"`
	ExpiresAt         time.Time `json:"expires_at"`
	CreatedAt         time.Time `json:"created_at"`
	Code              string    `json:"code,omitempty"`
}

type ConsumeDeviceEnrollment struct {
	EnrollmentID string `json:"enrollment_id"`
	Code         string `json:"code"`
	Hostname     string `json:"hostname"`
	Platform     string `json:"platform"`
	Version      string `json:"version"`
	PublicKey    string `json:"public_key"`
}

func validateEnrollmentInput(in CreateDeviceEnrollment) ([]string, error) {
	capabilities, err := device.ValidCapabilities(in.Capabilities)
	if err != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 128 || strings.TrimSpace(in.Workspace) == "" || len(in.Workspace) > 4096 {
		return nil, ErrInvalid
	}
	parsed, err := url.ParseRequestURI(in.ServerURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("%w: server_url must be an HTTP origin", ErrInvalid)
	}
	if in.ExpiresMinutes == 0 {
		in.ExpiresMinutes = 15
	}
	if in.ExpiresMinutes < 5 || in.ExpiresMinutes > 60 {
		return nil, ErrInvalid
	}
	return capabilities, nil
}

func (s *Store) CreateDeviceEnrollment(ctx context.Context, in CreateDeviceEnrollment) (IssuedDeviceEnrollment, error) {
	var result IssuedDeviceEnrollment
	capabilities, err := validateEnrollmentInput(in)
	if err != nil {
		return result, err
	}
	if in.ExpiresMinutes == 0 {
		in.ExpiresMinutes = 15
	}
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return result, err
	}
	result.Code = "jrv_enroll_" + base64.RawURLEncoding.EncodeToString(secret)
	digest := sha256.Sum256([]byte(result.Code))
	result.ID, result.Name, result.Capabilities = ID(), strings.TrimSpace(in.Name), capabilities
	result.Workspace, result.ServerURL = strings.TrimSpace(in.Workspace), strings.TrimRight(strings.TrimSpace(in.ServerURL), "/")
	// These columns remain populated while v0.1 enrollment records are supported.
	// New agents use only the outbound signed HTTPS connection.
	result.TemporalAddress, result.TemporalNamespace = "internal", "jarvis"
	result.Status, result.ExpiresAt = "pending", time.Now().UTC().Add(time.Duration(in.ExpiresMinutes)*time.Minute)
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO device_enrollments(id,created_by,name,capabilities,workspace,server_url,temporal_address,temporal_namespace,token_hash,expires_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 RETURNING ref,created_at`, result.ID, actorUserID(ctx), result.Name, jsonBytes(capabilities), result.Workspace, result.ServerURL, result.TemporalAddress, result.TemporalNamespace, digest[:], result.ExpiresAt).
			Scan(&result.Ref, &result.CreatedAt); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "device_enrollment.created", result.ID, map[string]any{"expires_at": result.ExpiresAt, "capabilities": capabilities})
	})
	if err != nil {
		result.Code = ""
		return result, err
	}
	return result, nil
}

func (s *Store) VerifyDeviceEnrollment(ctx context.Context, id, code string) (string, error) {
	var hash []byte
	var organizationID, status string
	var expires time.Time
	err := s.Pool.QueryRow(ctx, `SELECT organization_id,token_hash,enrollment_status,expires_at
	 FROM jarvis_enrollment_identity($1)`, id).Scan(&organizationID, &hash, &status, &expires)
	if err != nil {
		return "", normalize(err)
	}
	digest := sha256.Sum256([]byte(code))
	if status != "pending" || !expires.After(time.Now().UTC()) || subtle.ConstantTimeCompare(hash, digest[:]) != 1 {
		return "", ErrNotFound
	}
	return organizationID, nil
}

func (s *Store) ConsumeDeviceEnrollment(ctx context.Context, in ConsumeDeviceEnrollment) (json.RawMessage, error) {
	public, err := base64.RawStdEncoding.DecodeString(in.PublicKey)
	if err != nil || len(public) != ed25519.PublicKeySize || len(in.Hostname) > 255 || strings.TrimSpace(in.Platform) == "" || len(in.Platform) > 64 || strings.TrimSpace(in.Version) == "" || len(in.Version) > 64 {
		return nil, ErrInvalid
	}
	var deviceID string
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var enrollmentID, createdBy, name, status string
		var hash, capabilities []byte
		var expires time.Time
		if err := tx.QueryRow(ctx, `SELECT id,created_by,name,capabilities,token_hash,status,expires_at
		 FROM device_enrollments WHERE id=$1 OR ref=$1 FOR UPDATE`, in.EnrollmentID).
			Scan(&enrollmentID, &createdBy, &name, &capabilities, &hash, &status, &expires); err != nil {
			return err
		}
		digest := sha256.Sum256([]byte(in.Code))
		if status != "pending" || subtle.ConstantTimeCompare(hash, digest[:]) != 1 {
			return ErrNotFound
		}
		if !expires.After(time.Now().UTC()) {
			if _, updateErr := tx.Exec(ctx, "UPDATE device_enrollments SET status='expired',updated_at=now() WHERE id=$1", enrollmentID); updateErr != nil {
				return updateErr
			}
			return fmt.Errorf("%w: enrollment expired", ErrConflict)
		}
		deviceID = ID()
		fingerprint := device.Fingerprint(ed25519.PublicKey(public))
		if _, err := tx.Exec(ctx, `INSERT INTO devices(id,owner_id,name,hostname,platform,version,status,capabilities,public_key,key_fingerprint,task_queue,connection_mode)
		 VALUES($1,$2,$3,$4,$5,$6,'pending',$7,$8,$9,$10,'https_pull')`, deviceID, createdBy, name, strings.TrimSpace(in.Hostname), strings.TrimSpace(in.Platform), strings.TrimSpace(in.Version), capabilities, public, fingerprint, device.Queue(deviceID)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE device_enrollments SET status='consumed',consumed_at=now(),device_id=$2,updated_at=now() WHERE id=$1", enrollmentID, deviceID); err != nil {
			return err
		}
		return event(ctx, tx, "", "enrollment:"+enrollmentID, "device.enrolled", deviceID, map[string]any{"fingerprint": fingerprint, "status": "pending"})
	})
	if err != nil {
		return nil, err
	}
	return s.DeviceRecord(ctx, deviceID)
}

func (s *Store) RevokeDeviceEnrollment(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var canonical, status string
		if err := tx.QueryRow(ctx, "SELECT id,status FROM device_enrollments WHERE id=$1 OR ref=$1 FOR UPDATE", id).Scan(&canonical, &status); err != nil {
			return err
		}
		if status == "consumed" {
			return fmt.Errorf("%w: enrollment was already consumed", ErrConflict)
		}
		if status == "revoked" {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE device_enrollments SET status='revoked',updated_at=now() WHERE id=$1", canonical); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "device_enrollment.revoked", canonical, map[string]any{})
	})
}
