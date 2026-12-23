package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/OlegGitH/Rori/internal/apinex"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var providerName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)
var workspaceID = regexp.MustCompile(`^wrkspc_[A-Za-z0-9]+$`)

type CredentialInput struct {
	Provider    string `json:"provider"`
	Label       string `json:"label"`
	BaseURL     string `json:"base_url"`
	WorkspaceID string `json:"workspace_id"`
	Ciphertext  []byte `json:"-"`
	Nonce       []byte `json:"-"`
	LastFour    string `json:"-"`
	KeyVersion  int    `json:"-"`
}

type SealedCredential struct {
	ID, Provider, Label, BaseURL, WorkspaceID, LastFour, Status string
	Ciphertext, Nonce                                           []byte
	KeyVersion                                                  int
	CreatedAt, UpdatedAt                                        time.Time
	LastUsedAt                                                  *time.Time
}

func validateCredential(in CredentialInput) error {
	if !providerName.MatchString(in.Provider) || strings.TrimSpace(in.Label) == "" || len(in.Label) > 128 || len(in.Ciphertext) == 0 || len(in.Nonce) == 0 || len(in.LastFour) != 4 || in.KeyVersion <= 0 {
		return ErrInvalid
	}
	if in.WorkspaceID != "" && (in.Provider != "anthropic" || !workspaceID.MatchString(in.WorkspaceID)) {
		return ErrInvalid
	}
	if in.Provider == "apinex" && !apinex.ValidEndpoint(in.BaseURL) {
		return ErrInvalid
	}
	if in.BaseURL == "" {
		return nil
	}
	u, err := url.Parse(in.BaseURL)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "mock-openai"))) {
		return fmt.Errorf("%w: provider endpoint must use HTTPS or a loopback test address", ErrInvalid)
	}
	return nil
}

const credentialProjection = `jsonb_build_object('id',id,'provider',provider,'label',label,'base_url',base_url,'workspace_id',workspace_id,'last_four',last_four,'status',status,'key_version',key_version,'created_at',created_at,'updated_at',updated_at,'last_used_at',last_used_at,'last_tested_at',last_tested_at,'last_test_status',last_test_status,'last_test_model',last_test_model,'last_test_latency_ms',last_test_latency_ms)`

func (s *Store) ListCredentials(ctx context.Context) ([]json.RawMessage, error) {
	result := []json.RawMessage{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+credentialProjection+" FROM provider_credentials ORDER BY provider,label,created_at")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var data []byte
			if err = rows.Scan(&data); err != nil {
				return err
			}
			result = append(result, data)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Store) CreateCredential(ctx context.Context, id string, in CredentialInput) (json.RawMessage, error) {
	if id == "" || validateCredential(in) != nil {
		return nil, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO provider_credentials(id,provider,label,base_url,workspace_id,ciphertext,nonce,last_four,key_version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, in.Provider, strings.TrimSpace(in.Label), in.BaseURL, in.WorkspaceID, in.Ciphertext, in.Nonce, in.LastFour, in.KeyVersion)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "credential.created", id, map[string]any{"provider": in.Provider, "label": strings.TrimSpace(in.Label)})
	})
	if err != nil {
		return nil, err
	}
	return s.CredentialMetadata(ctx, id)
}

func (s *Store) CredentialMetadata(ctx context.Context, id string) (json.RawMessage, error) {
	var data []byte
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT "+credentialProjection+" FROM provider_credentials WHERE id=$1", id).Scan(&data)
	})
	return data, normalize(err)
}

func (s *Store) CredentialIdentity(ctx context.Context, id string) (provider, label, baseURL, workspace string, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT provider,label,base_url,workspace_id FROM provider_credentials WHERE id=$1 AND status='active'`, id).Scan(&provider, &label, &baseURL, &workspace)
	})
	err = normalize(err)
	return
}

// CredentialForTest returns one exact active credential. It does not update
// usage metadata; the API records the test outcome after the provider responds.
func (s *Store) CredentialForTest(ctx context.Context, id string) (SealedCredential, error) {
	var out SealedCredential
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id,provider,label,base_url,workspace_id,ciphertext,nonce,last_four,status,key_version,created_at,updated_at,last_used_at FROM provider_credentials WHERE id=$1 AND status='active'`, id).Scan(
			&out.ID, &out.Provider, &out.Label, &out.BaseURL, &out.WorkspaceID, &out.Ciphertext, &out.Nonce, &out.LastFour, &out.Status, &out.KeyVersion, &out.CreatedAt, &out.UpdatedAt, &out.LastUsedAt,
		)
	})
	if err = normalize(err); err != nil {
		return SealedCredential{}, err
	}
	if out.KeyVersion != 1 && out.KeyVersion != 2 {
		return SealedCredential{}, errors.New("unsupported credential key version")
	}
	return out, nil
}

func (s *Store) RecordCredentialTest(ctx context.Context, id, provider, model, workspace, outcome string, latencyMS int64) error {
	if id == "" || provider == "" || model == "" || (outcome != "succeeded" && outcome != "failed") || latencyMS < 0 {
		return ErrInvalid
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provider_credentials WHERE id=$1 AND provider=$2 AND status='active')`, id, provider).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		status := "failed"
		if outcome == "succeeded" {
			status = "connected"
		}
		if workspace != "" && (provider != "anthropic" || !workspaceID.MatchString(workspace)) {
			return ErrInvalid
		}
		_, err := tx.Exec(ctx, `UPDATE provider_credentials SET workspace_id=CASE WHEN $2 <> '' THEN $2 ELSE workspace_id END,last_tested_at=now(),last_test_status=$3,last_test_model=$4,last_test_latency_ms=$5,last_used_at=CASE WHEN $3='connected' THEN now() ELSE last_used_at END WHERE id=$1`, id, workspace, status, model, latencyMS)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "credential.test."+outcome, id, map[string]any{
			"provider": provider, "model": model, "latency_ms": latencyMS,
		})
	})
}

func (s *Store) RotateCredential(ctx context.Context, id string, in CredentialInput) (json.RawMessage, error) {
	if id == "" || validateCredential(in) != nil {
		return nil, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var provider string
		err := tx.QueryRow(ctx, `UPDATE provider_credentials SET ciphertext=$2,nonce=$3,last_four=$4,key_version=$5,base_url=$6,workspace_id=$7,status='active',last_test_status=NULL,last_tested_at=NULL,last_test_model='',last_test_latency_ms=NULL,updated_at=now() WHERE id=$1 AND provider=$8 RETURNING provider`, id, in.Ciphertext, in.Nonce, in.LastFour, in.KeyVersion, in.BaseURL, in.WorkspaceID, in.Provider).Scan(&provider)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "credential.rotated", id, map[string]any{"provider": provider})
	})
	if err != nil {
		return nil, err
	}
	return s.CredentialMetadata(ctx, id)
}

func (s *Store) RevokeCredential(ctx context.Context, id string) (json.RawMessage, error) {
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var provider string
		err := tx.QueryRow(ctx, `UPDATE provider_credentials SET status='revoked',ciphertext=NULL,nonce=NULL,updated_at=now() WHERE id=$1 AND status='active' RETURNING provider`, id).Scan(&provider)
		if err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "credential.revoked", id, map[string]any{"provider": provider})
	})
	if err != nil {
		return nil, err
	}
	return s.CredentialMetadata(ctx, id)
}

func (s *Store) ActiveCredential(ctx context.Context, provider string) (SealedCredential, error) {
	var out SealedCredential
	err := s.tx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id,provider,label,base_url,workspace_id,ciphertext,nonce,last_four,status,key_version,created_at,updated_at,last_used_at FROM provider_credentials WHERE provider=$1 AND status='active' ORDER BY updated_at DESC,id DESC LIMIT 1 FOR UPDATE`, provider).Scan(&out.ID, &out.Provider, &out.Label, &out.BaseURL, &out.WorkspaceID, &out.Ciphertext, &out.Nonce, &out.LastFour, &out.Status, &out.KeyVersion, &out.CreatedAt, &out.UpdatedAt, &out.LastUsedAt)
		if err != nil {
			return err
		}
		if out.KeyVersion != 1 && out.KeyVersion != 2 {
			return errors.New("unsupported credential key version")
		}
		if _, err = tx.Exec(ctx, "UPDATE provider_credentials SET last_used_at=now() WHERE id=$1", out.ID); err != nil {
			return err
		}
		return event(ctx, tx, "", "worker", "credential.used", out.ID, map[string]any{"provider": provider})
	})
	return out, err
}

// ProviderConnected reports whether the newest active credential completed a
// successful bounded generation. It never reads or returns the secret.
func (s *Store) ProviderConnected(ctx context.Context, provider string) (bool, error) {
	if provider == "apinex" {
		gate, e := s.APINexIntegration(ctx)
		if e != nil || !gate.Enabled {
			return false, e
		}
	}
	var connected bool
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM provider_credentials WHERE provider=$1 AND status='active' AND last_test_status='connected')`, provider).Scan(&connected)
	})
	return connected, err
}

// ReencryptCredentials atomically replaces each active legacy envelope for one
// tenant. Plaintext exists only in process memory and is never returned or logged.
func (s *Store) ReencryptCredentials(ctx context.Context, open func(string, string, []byte, []byte) (string, error), seal func(string, string, string) ([]byte, []byte, error), targetVersion int) (int, error) {
	if targetVersion <= 1 {
		return 0, ErrInvalid
	}
	updated := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id,provider,ciphertext,nonce FROM provider_credentials WHERE status='active' AND key_version<>$1 FOR UPDATE`, targetVersion)
		if err != nil {
			return err
		}
		type item struct {
			id, provider      string
			ciphertext, nonce []byte
		}
		var items []item
		for rows.Next() {
			var value item
			if err = rows.Scan(&value.id, &value.provider, &value.ciphertext, &value.nonce); err != nil {
				rows.Close()
				return err
			}
			items = append(items, value)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, value := range items {
			plain, openErr := open(value.id, value.provider, value.ciphertext, value.nonce)
			if openErr != nil {
				return openErr
			}
			ciphertext, nonce, sealErr := seal(value.id, value.provider, plain)
			plain = ""
			if sealErr != nil {
				return sealErr
			}
			if _, err = tx.Exec(ctx, `UPDATE provider_credentials SET ciphertext=$2,nonce=$3,key_version=$4,updated_at=now() WHERE id=$1`, value.id, ciphertext, nonce, targetVersion); err != nil {
				return err
			}
			if err = event(ctx, tx, "", "system", "credential.reencrypted", value.id, map[string]any{"provider": value.provider, "key_version": targetVersion}); err != nil {
				return err
			}
			updated++
		}
		return nil
	})
	return updated, err
}
