package state

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	cg "paro/internal/cyberguard"
)

// CyberGuard 0.1: what Rori records about identity abuse, planted
// honeytokens, the assets it protects and the threats it expects. Nothing in
// this file changes authority; it only makes attacks visible and reviewable.

// AuthFailure is one refused authentication.
type AuthFailure struct {
	ID        int64     `json:"id"`
	Method    string    `json:"method"`
	TokenHint string    `json:"token_hint"`
	RemoteIP  string    `json:"remote_ip"`
	UserAgent string    `json:"user_agent"`
	Path      string    `json:"path"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// TokenHint identifies a presented token for correlation without storing
// it: the first 12 hex characters of its SHA-256.
func TokenHint(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])[:12]
}

func clip(value string, limit int) string {
	value = strings.ToValidUTF8(strings.TrimSpace(value), "")
	if len(value) > limit {
		return value[:limit]
	}
	return value
}

// RecordAuthFailure stores a refused authentication. It runs outside any
// organization context; attribution happens inside the database function.
func (s *Store) RecordAuthFailure(ctx context.Context, token, method, remoteIP, userAgent, path, reason string) error {
	var hash []byte
	if token != "" {
		sum := sha256.Sum256([]byte(token))
		hash = sum[:]
	}
	switch method {
	case "bearer", "honeytoken", "session", "device", "alien", "none":
	default:
		method = "none"
	}
	_, err := s.Pool.Exec(ctx, `SELECT jarvis_record_auth_failure($1,$2,$3,$4,$5,$6,$7)`,
		hash, method, TokenHint(token), clip(remoteIP, 64), clip(userAgent, 200), clip(path, 200), clip(reason, 120))
	return err
}

// AuthFailures lists the failures attributed to the organization bound to ctx.
func (s *Store) AuthFailures(ctx context.Context, hours, limit int) ([]AuthFailure, error) {
	if hours <= 0 || hours > 24*30 {
		hours = 24
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.Pool.Query(ctx, `SELECT id,method,token_hint,remote_ip,user_agent,path,reason,created_at FROM jarvis_auth_failures($1,$2,$3)`, OrganizationID(ctx), hours, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []AuthFailure{}
	for rows.Next() {
		var f AuthFailure
		if err = rows.Scan(&f.ID, &f.Method, &f.TokenHint, &f.RemoteIP, &f.UserAgent, &f.Path, &f.Reason, &f.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, f)
	}
	return result, rows.Err()
}

// UnattributedAuthFailures counts refusals that match no organization's
// tokens, for platform administrators.
func (s *Store) UnattributedAuthFailures(ctx context.Context, hours int) (int64, error) {
	var n int64
	err := s.Pool.QueryRow(ctx, `SELECT jarvis_unattributed_auth_failures($1)`, hours).Scan(&n)
	return n, err
}

// PruneAuthFailures removes failures older than the retention window.
func (s *Store) PruneAuthFailures(ctx context.Context, days int) (int64, error) {
	var n int64
	err := s.Pool.QueryRow(ctx, `SELECT jarvis_prune_auth_failures($1)`, days).Scan(&n)
	return n, err
}

// TouchTokenOrigin records where a token was just used from. It reports
// whether that address is new for the token and whether the token had any
// recorded address before, so the first use after this upgrade is not an
// alarm.
func (s *Store) TouchTokenOrigin(ctx context.Context, credentialID, remoteIP, userAgent string) (newOrigin, hadOrigins bool, err error) {
	remoteIP, userAgent = clip(remoteIP, 64), clip(userAgent, 200)
	if credentialID == "" || remoteIP == "" {
		return false, false, nil
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var known []string
		if err := tx.QueryRow(ctx, `SELECT known_ips FROM user_tokens WHERE id=$1 AND organization_id=jarvis_current_organization() FOR UPDATE`, credentialID).Scan(&known); err != nil {
			return err
		}
		hadOrigins = len(known) > 0
		for _, ip := range known {
			if ip == remoteIP {
				_, err := tx.Exec(ctx, `UPDATE user_tokens SET last_ip=$2,last_user_agent=$3 WHERE id=$1`, credentialID, remoteIP, userAgent)
				return err
			}
		}
		newOrigin = true
		if len(known) >= 20 {
			known = known[len(known)-19:]
		}
		known = append(known, remoteIP)
		if _, err := tx.Exec(ctx, `UPDATE user_tokens SET last_ip=$2,last_user_agent=$3,known_ips=$4 WHERE id=$1`, credentialID, remoteIP, userAgent, known); err != nil {
			return err
		}
		if !hadOrigins {
			return nil
		}
		return event(ctx, tx, "", "system", "user_token.new_origin", credentialID, map[string]any{"remote_ip": remoteIP, "user_agent": userAgent, "known": len(known)})
	})
	return newOrigin, hadOrigins, normalize(err)
}

// Honeytoken is a decoy credential. Its value is shown once at creation.
type Honeytoken struct {
	ID            string     `json:"id"`
	Ref           string     `json:"ref"`
	Label         string     `json:"label"`
	Placement     string     `json:"placement"`
	CreatedBy     string     `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
	RevokedAt     *time.Time `json:"revoked_at"`
	LastTrippedAt *time.Time `json:"last_tripped_at"`
	Trips         int        `json:"trips"`
	Token         string     `json:"token,omitempty"`
}

const honeytokenColumns = `id,ref,label,placement,created_by,created_at,revoked_at,last_tripped_at,trips`

func scanHoneytoken(row pgx.Row) (Honeytoken, error) {
	var h Honeytoken
	err := row.Scan(&h.ID, &h.Ref, &h.Label, &h.Placement, &h.CreatedBy, &h.CreatedAt, &h.RevokedAt, &h.LastTrippedAt, &h.Trips)
	return h, err
}

// CreateHoneytoken plants a decoy that is indistinguishable from a personal
// token. Only its hash is stored.
func (s *Store) CreateHoneytoken(ctx context.Context, label, placement string) (Honeytoken, error) {
	label, placement = clip(label, 120), clip(placement, 500)
	if label == "" {
		return Honeytoken{}, fmt.Errorf("%w: a label is required", ErrInvalid)
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return Honeytoken{}, err
	}
	token := "jv_pat_" + base64.RawURLEncoding.EncodeToString(secret)
	digest := sha256.Sum256([]byte(token))
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM honeytokens WHERE organization_id=jarvis_current_organization() AND revoked_at IS NULL`).Scan(&n); err != nil {
			return err
		}
		if n >= 50 {
			return fmt.Errorf("%w: at most 50 active honeytokens", ErrConflict)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO honeytokens(id,label,placement,token_hash,created_by) VALUES($1,$2,$3,$4,$5)`, id, label, placement, digest[:], actorLabel(ctx)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "honeytoken.created", id, map[string]any{"label": label})
	})
	if err != nil {
		return Honeytoken{}, err
	}
	h, err := s.Honeytoken(ctx, id)
	h.Token = token
	return h, err
}

func (s *Store) Honeytoken(ctx context.Context, id string) (Honeytoken, error) {
	var h Honeytoken
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		h, err = scanHoneytoken(tx.QueryRow(ctx, `SELECT `+honeytokenColumns+` FROM honeytokens WHERE id=$1`, id))
		return err
	})
	return h, err
}

func (s *Store) Honeytokens(ctx context.Context) ([]Honeytoken, error) {
	result := []Honeytoken{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+honeytokenColumns+` FROM honeytokens ORDER BY revoked_at IS NOT NULL, created_at DESC LIMIT 200`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			h, err := scanHoneytoken(rows)
			if err != nil {
				return err
			}
			result = append(result, h)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Store) RevokeHoneytoken(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE honeytokens SET revoked_at=now() WHERE id=$1 AND revoked_at IS NULL`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "honeytoken.revoked", id, map[string]any{})
	})
}

// HoneytokenTrip is a presented honeytoken resolved to its owner.
type HoneytokenTrip struct {
	OrganizationID, ID, Label, Placement string
}

// CheckHoneytoken reports whether token is an active honeytoken. It runs
// before any organization is known.
func (s *Store) CheckHoneytoken(ctx context.Context, token string) (HoneytokenTrip, bool, error) {
	var trip HoneytokenTrip
	if len(token) < 32 || len(token) > 256 {
		return trip, false, nil
	}
	digest := sha256.Sum256([]byte(token))
	err := s.Pool.QueryRow(ctx, `SELECT organization_id,id,label,placement FROM jarvis_honeytoken_identity($1)`, digest[:]).
		Scan(&trip.OrganizationID, &trip.ID, &trip.Label, &trip.Placement)
	if err == pgx.ErrNoRows {
		return trip, false, nil
	}
	return trip, err == nil, err
}

// TripHoneytoken records a use of the decoy: a critical finding, an open
// incident and an audit event in the owning organization.
func (s *Store) TripHoneytoken(ctx context.Context, trip HoneytokenTrip, remoteIP, userAgent, path string) error {
	ctx = WithOrganization(WithActor(ctx, "system"), trip.OrganizationID)
	remoteIP, userAgent, path = clip(remoteIP, 64), clip(userAgent, 200), clip(path, 200)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE honeytokens SET trips=trips+1,last_tripped_at=now() WHERE id=$1`, trip.ID); err != nil {
			return err
		}
		return event(ctx, tx, "", "system", "honeytoken.tripped", trip.ID, map[string]any{"label": trip.Label, "remote_ip": remoteIP, "user_agent": userAgent, "path": path})
	})
	if err != nil {
		return err
	}
	day := time.Now().UTC().Format("2006-01-02")
	created, err := s.RecordFinding(ctx, FindingInput{Kind: "honeytoken", Rule: "honeytoken-used", Severity: "critical",
		Title:       "A planted decoy credential was used: " + trip.Label,
		Detail:      "Someone presented the honeytoken \"" + trip.Label + "\" (planted at: " + trip.Placement + ") from " + remoteIP + " to " + path + ". The decoy grants nothing, so this is a copy of something that was never meant to leave its place.",
		SubjectType: "honeytoken", SubjectID: trip.ID, Evidence: map[string]any{"remote_ip": remoteIP, "user_agent": userAgent, "path": path},
		Fingerprint: "honeytoken-used:" + trip.ID + ":" + remoteIP + ":" + day})
	if err != nil || !created {
		return err
	}
	var findingID string
	if err = s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id FROM security_findings WHERE fingerprint=$1`, "honeytoken-used:"+trip.ID+":"+remoteIP+":"+day).Scan(&findingID)
	}); err != nil {
		return err
	}
	_, err = s.OpenIncident(ctx, "Honeytoken used: "+trip.Label, "critical", "A decoy credential was presented from "+remoteIP+". Find where it was copied from, rotate every real credential stored nearby, and review that source's access.", []string{findingID})
	return err
}

// ProtectedAsset is one thing CyberGuard watches over.
type ProtectedAsset struct {
	ID        string    `json:"id"`
	Ref       string    `json:"ref"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	URL       string    `json:"url"`
	Version   string    `json:"version"`
	Exposure  string    `json:"exposure"`
	Owner     string    `json:"owner"`
	Telemetry []string  `json:"telemetry"`
	Notes     string    `json:"notes"`
	Status    string    `json:"status"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AssetInput struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	URL       string   `json:"url"`
	Version   string   `json:"version"`
	Exposure  string   `json:"exposure"`
	Owner     string   `json:"owner"`
	Telemetry []string `json:"telemetry"`
	Notes     string   `json:"notes"`
	Status    string   `json:"status"`
}

var assetKinds = map[string]bool{"application": true, "service": true, "endpoint": true, "database": true, "identity_provider": true, "repository": true}
var assetExposures = map[string]bool{"private": true, "invited": true, "public": true}

// AssetTelemetry are the sensor classes an asset can report through.
var AssetTelemetry = []string{"application", "identity", "endpoint", "network", "supply_chain"}

func validateAsset(in *AssetInput, create bool) error {
	in.Name, in.URL, in.Version, in.Owner, in.Notes = clip(in.Name, 120), clip(in.URL, 500), clip(in.Version, 64), clip(in.Owner, 120), clip(in.Notes, 2000)
	if create {
		if in.Exposure == "" {
			in.Exposure = "private"
		}
		if in.Status == "" {
			in.Status = "active"
		}
	}
	switch {
	case create && in.Name == "":
		return fmt.Errorf("%w: a name is required", ErrInvalid)
	case (create || in.Kind != "") && !assetKinds[in.Kind]:
		return fmt.Errorf("%w: kind must be application, service, endpoint, database, identity_provider or repository", ErrInvalid)
	case in.Exposure != "" && !assetExposures[in.Exposure]:
		return fmt.Errorf("%w: exposure must be private, invited or public", ErrInvalid)
	case in.Status != "" && in.Status != "active" && in.Status != "retired":
		return fmt.Errorf("%w: status must be active or retired", ErrInvalid)
	case in.URL != "" && !strings.HasPrefix(in.URL, "https://") && !strings.HasPrefix(in.URL, "http://"):
		return fmt.Errorf("%w: url must start with http:// or https://", ErrInvalid)
	}
	for _, t := range in.Telemetry {
		known := false
		for _, allowed := range AssetTelemetry {
			known = known || t == allowed
		}
		if !known {
			return fmt.Errorf("%w: telemetry must be one of %s", ErrInvalid, strings.Join(AssetTelemetry, ", "))
		}
	}
	return nil
}

const assetColumns = `id,ref,name,kind,url,version,exposure,owner,telemetry,notes,status,created_by,created_at,updated_at`

func scanAsset(row pgx.Row) (ProtectedAsset, error) {
	var a ProtectedAsset
	err := row.Scan(&a.ID, &a.Ref, &a.Name, &a.Kind, &a.URL, &a.Version, &a.Exposure, &a.Owner, &a.Telemetry, &a.Notes, &a.Status, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt)
	if a.Telemetry == nil {
		a.Telemetry = []string{}
	}
	return a, err
}

func (s *Store) CreateAsset(ctx context.Context, in AssetInput) (ProtectedAsset, error) {
	if err := validateAsset(&in, true); err != nil {
		return ProtectedAsset{}, err
	}
	if in.Telemetry == nil {
		in.Telemetry = []string{}
	}
	id := ID()
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM protected_assets WHERE organization_id=jarvis_current_organization()`).Scan(&n); err != nil {
			return err
		}
		if n >= 500 {
			return fmt.Errorf("%w: at most 500 assets", ErrConflict)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO protected_assets(id,name,kind,url,version,exposure,owner,telemetry,notes,status,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			id, in.Name, in.Kind, in.URL, in.Version, in.Exposure, in.Owner, in.Telemetry, in.Notes, in.Status, actorLabel(ctx)); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "asset.enrolled", id, map[string]any{"name": in.Name, "kind": in.Kind, "exposure": in.Exposure})
	})
	if err != nil {
		return ProtectedAsset{}, err
	}
	return s.Asset(ctx, id)
}

func (s *Store) Asset(ctx context.Context, id string) (ProtectedAsset, error) {
	var a ProtectedAsset
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		a, err = scanAsset(tx.QueryRow(ctx, `SELECT `+assetColumns+` FROM protected_assets WHERE id=$1 OR ref=$1`, id))
		return err
	})
	return a, err
}

func (s *Store) Assets(ctx context.Context) ([]ProtectedAsset, error) {
	result := []ProtectedAsset{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+assetColumns+` FROM protected_assets ORDER BY status='retired', name, id LIMIT 500`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAsset(rows)
			if err != nil {
				return err
			}
			result = append(result, a)
		}
		return rows.Err()
	})
	return result, err
}

func (s *Store) UpdateAsset(ctx context.Context, id string, in AssetInput) (ProtectedAsset, error) {
	if err := validateAsset(&in, false); err != nil {
		return ProtectedAsset{}, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE protected_assets SET name=COALESCE(NULLIF($2,''),name),kind=COALESCE(NULLIF($3,''),kind),url=CASE WHEN $4::text IS NULL THEN url ELSE $4 END,
		 version=CASE WHEN $5::text IS NULL THEN version ELSE $5 END,exposure=COALESCE(NULLIF($6,''),exposure),owner=CASE WHEN $7::text IS NULL THEN owner ELSE $7 END,
		 telemetry=COALESCE($8,telemetry),notes=CASE WHEN $9::text IS NULL THEN notes ELSE $9 END,status=COALESCE(NULLIF($10,''),status),updated_at=now() WHERE id=$1`,
			id, in.Name, in.Kind, nullable(in.URL), nullable(in.Version), in.Exposure, nullable(in.Owner), in.Telemetry, nullable(in.Notes), in.Status)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "asset.updated", id, map[string]any{"exposure": in.Exposure, "status": in.Status})
	})
	if err != nil {
		return ProtectedAsset{}, err
	}
	return s.Asset(ctx, id)
}

func (s *Store) DeleteAsset(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM protected_assets WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return event(ctx, tx, "", "user", "asset.removed", id, map[string]any{})
	})
}

// ThreatHypothesis is an expected attack path with a review date and an
// expiry. It is a proposal, never a prediction.
type ThreatHypothesis struct {
	ID          string            `json:"id"`
	Ref         string            `json:"ref"`
	Title       string            `json:"title"`
	HorizonDays int               `json:"horizon_days"`
	Status      string            `json:"status"`
	Assets      []string          `json:"assets"`
	Fields      map[string]string `json:"fields"`
	Owner       string            `json:"owner"`
	ReviewAt    time.Time         `json:"review_at"`
	ExpiresAt   time.Time         `json:"expires_at"`
	Revision    int               `json:"revision"`
	EvidenceIDs []string          `json:"evidence_ids"`
	ReviewedBy  *string           `json:"reviewed_by"`
	CreatedBy   string            `json:"created_by"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type HypothesisInput struct {
	EvidenceIDs      []string          `json:"evidence_ids"`
	ExpectedRevision int               `json:"expected_revision"`
	Key              string            `json:"operation_key"`
	Title            string            `json:"title"`
	HorizonDays      int               `json:"horizon_days"`
	Status           string            `json:"status"`
	Assets           []string          `json:"assets"`
	Fields           map[string]string `json:"fields"`
	Owner            string            `json:"owner"`
}

// HypothesisFields are the sections every hypothesis records.
var HypothesisFields = []string{"preconditions", "sequence", "support", "contradictions", "impact", "confidence", "indicators", "verification", "prevention"}
var hypothesisStatuses = map[string]bool{"proposed": true, "under_review": true, "supported": true, "contradicted": true, "expired": true, "unresolved": true}

func validateHypothesis(in *HypothesisInput, create bool) error {
	in.Title, in.Owner = clip(in.Title, 200), clip(in.Owner, 120)
	if create && in.Status == "" {
		in.Status = "proposed"
	}
	switch {
	case create && in.Title == "":
		return fmt.Errorf("%w: a title is required", ErrInvalid)
	case (create || in.HorizonDays != 0) && in.HorizonDays != 7 && in.HorizonDays != 30 && in.HorizonDays != 90:
		return fmt.Errorf("%w: horizon_days must be 7, 30 or 90", ErrInvalid)
	case in.Status != "" && !hypothesisStatuses[in.Status]:
		return fmt.Errorf("%w: unknown status", ErrInvalid)
	case len(in.Assets) > 50:
		return fmt.Errorf("%w: at most 50 assets", ErrInvalid)
	}
	for key, value := range in.Fields {
		known := false
		for _, field := range HypothesisFields {
			known = known || key == field
		}
		if !known {
			return fmt.Errorf("%w: unknown field %q", ErrInvalid, key)
		}
		if len(value) > 4000 {
			return fmt.Errorf("%w: field %s is too long", ErrInvalid, key)
		}
		in.Fields[key] = strings.TrimSpace(value)
	}
	for i, a := range in.Assets {
		in.Assets[i] = clip(a, 120)
	}
	return nil
}

const hypothesisColumns = `id,ref,title,horizon_days,status,assets,fields,owner,review_at,expires_at,revision,created_by,created_at,updated_at,evidence_ids,reviewed_by`

func scanHypothesis(row pgx.Row) (ThreatHypothesis, error) {
	var h ThreatHypothesis
	var fields []byte
	err := row.Scan(&h.ID, &h.Ref, &h.Title, &h.HorizonDays, &h.Status, &h.Assets, &fields, &h.Owner, &h.ReviewAt, &h.ExpiresAt, &h.Revision, &h.CreatedBy, &h.CreatedAt, &h.UpdatedAt, &h.EvidenceIDs, &h.ReviewedBy)
	if err == nil {
		err = json.Unmarshal(fields, &h.Fields)
	}
	if h.EvidenceIDs == nil {
		h.EvidenceIDs = []string{}
	}
	if h.Assets == nil {
		h.Assets = []string{}
	}
	if h.Fields == nil {
		h.Fields = map[string]string{}
	}
	return h, err
}

func (s *Store) CreateHypothesis(ctx context.Context, in HypothesisInput) (ThreatHypothesis, error) {
	if err := validateHypothesis(&in, true); err != nil {
		return ThreatHypothesis{}, err
	}
	if in.Status != "proposed" {
		return ThreatHypothesis{}, fmt.Errorf("%w: new hypotheses must be proposed", ErrInvalid)
	}
	if in.Key == "" {
		in.Key = ID()
	}
	if len(in.Key) > 160 {
		return ThreatHypothesis{}, ErrInvalid
	}
	if in.Assets == nil {
		in.Assets = []string{}
	}
	if in.EvidenceIDs == nil {
		in.EvidenceIDs = []string{}
	}
	if in.Fields == nil {
		in.Fields = map[string]string{}
	}
	id := ID()
	hash := cg.Digest(in)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,13)),set_config('jarvis.actor',$2,true)", OrganizationID(ctx)+in.Key, auditActor(ctx, "user")); err != nil {
			return err
		}
		var previous string
		err := tx.QueryRow(ctx, "SELECT id,request_hash FROM threat_hypotheses WHERE operation_key=$1", in.Key).Scan(&id, &previous)
		if err == nil {
			if previous != hash {
				return ErrConflict
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if err = cgHypothesisReferences(ctx, tx, in.Assets, in.EvidenceIDs); err != nil {
			return err
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM threat_hypotheses").Scan(&count); err != nil {
			return err
		}
		if count >= 1000 {
			return ErrConflict
		}
		now := time.Now().UTC()
		review := now.Add(time.Duration(in.HorizonDays) * 24 * time.Hour / 2)
		expires := now.Add(time.Duration(in.HorizonDays) * 24 * time.Hour)
		if _, err = tx.Exec(ctx, `INSERT INTO threat_hypotheses(id,title,horizon_days,status,assets,fields,owner,review_at,expires_at,created_by,evidence_ids,operation_key,request_hash) VALUES($1,$2,$3,'proposed',$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, in.Title, in.HorizonDays, in.Assets, jsonBytes(in.Fields), in.Owner, review, expires, actorLabel(ctx), in.EvidenceIDs, in.Key, hash); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "hypothesis.proposed", id, map[string]any{"title": in.Title, "horizon_days": in.HorizonDays})
	})
	if err != nil {
		return ThreatHypothesis{}, err
	}
	return s.Hypothesis(ctx, id)
}

func (s *Store) Hypothesis(ctx context.Context, id string) (ThreatHypothesis, error) {
	var h ThreatHypothesis
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		h, err = scanHypothesis(tx.QueryRow(ctx, `SELECT `+hypothesisColumns+` FROM threat_hypotheses WHERE id=$1 OR ref=$1`, id))
		return err
	})
	return h, err
}

func (s *Store) Hypotheses(ctx context.Context) ([]ThreatHypothesis, error) {
	result := []ThreatHypothesis{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+hypothesisColumns+` FROM threat_hypotheses ORDER BY status IN ('expired','contradicted'), review_at, id LIMIT 500`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			h, err := scanHypothesis(rows)
			if err != nil {
				return err
			}
			result = append(result, h)
		}
		return rows.Err()
	})
	return result, err
}

// UpdateHypothesis records a revision. Changing the status or any field
// increments the revision; immutable snapshots preserve the complete content.
func (s *Store) UpdateHypothesis(ctx context.Context, id string, in HypothesisInput) (ThreatHypothesis, error) {
	if err := validateHypothesis(&in, false); err != nil {
		return ThreatHypothesis{}, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('jarvis.actor',$1,true)", auditActor(ctx, "user")); err != nil {
			return err
		}
		current, err := scanHypothesis(tx.QueryRow(ctx, "SELECT "+hypothesisColumns+" FROM threat_hypotheses WHERE id=$1 OR ref=$1 FOR UPDATE", id))
		if err != nil {
			return err
		}
		id = current.ID
		if in.ExpectedRevision != 0 && in.ExpectedRevision != current.Revision {
			return ErrConflict
		}
		transitions := map[string][]string{"proposed": {"under_review", "contradicted"}, "under_review": {"supported", "contradicted", "unresolved"}, "supported": {"under_review", "contradicted"}, "contradicted": {"under_review"}, "expired": {"under_review"}, "unresolved": {"under_review"}}
		if in.Status != "" && in.Status != current.Status && !cg.Has(transitions[current.Status], in.Status) {
			return fmt.Errorf("%w: invalid review transition", ErrConflict)
		}
		if current.Status == "expired" && in.Status == "under_review" && in.HorizonDays == 0 {
			return fmt.Errorf("%w: explicitly renew the horizon", ErrInvalid)
		}
		before := cg.Digest(map[string]any{"title": current.Title, "fields": current.Fields, "assets": current.Assets, "evidence": current.EvidenceIDs})
		for key, value := range in.Fields {
			current.Fields[key] = value
		}
		if in.Title != "" {
			current.Title = in.Title
		}
		if in.Assets != nil {
			current.Assets = in.Assets
		}
		if in.EvidenceIDs != nil {
			current.EvidenceIDs = in.EvidenceIDs
		}
		if in.Owner != "" {
			current.Owner = in.Owner
		}
		if err = cgHypothesisReferences(ctx, tx, current.Assets, current.EvidenceIDs); err != nil {
			return err
		}
		changed := before != cg.Digest(map[string]any{"title": current.Title, "fields": current.Fields, "assets": current.Assets, "evidence": current.EvidenceIDs})
		if in.Status == "supported" {
			if in.ExpectedRevision == 0 || changed || len(current.Assets) == 0 || len(current.EvidenceIDs) == 0 {
				return fmt.Errorf("%w: review the exact asset-linked evidence revision first", ErrConflict)
			}
			for _, key := range []string{"preconditions", "support", "impact", "confidence", "verification", "prevention", "contradictions"} {
				if strings.TrimSpace(current.Fields[key]) == "" {
					return fmt.Errorf("%w: %s is required for support", ErrInvalid, key)
				}
			}
			reviewer := auditActor(ctx, "user")
			current.ReviewedBy = &reviewer
		}
		if current.Status == "supported" && changed {
			current.Status = "proposed"
			current.ReviewedBy = nil
		} else if in.Status != "" {
			current.Status = in.Status
		}
		review, expires := current.ReviewAt, current.ExpiresAt
		if in.HorizonDays != 0 {
			now := time.Now().UTC()
			current.HorizonDays = in.HorizonDays
			review = now.Add(time.Duration(in.HorizonDays) * 24 * time.Hour / 2)
			expires = now.Add(time.Duration(in.HorizonDays) * 24 * time.Hour)
		}
		if _, err = tx.Exec(ctx, `UPDATE threat_hypotheses SET title=$2,horizon_days=$3,status=$4,assets=$5,fields=$6,owner=$7,review_at=$8,expires_at=$9,revision=revision+1,updated_at=now(),evidence_ids=$10,reviewed_by=$11 WHERE id=$1`, id, current.Title, current.HorizonDays, current.Status, current.Assets, jsonBytes(current.Fields), current.Owner, review, expires, current.EvidenceIDs, current.ReviewedBy); err != nil {
			return err
		}
		return event(ctx, tx, "", "user", "hypothesis.revised", id, map[string]any{"status": current.Status, "revision": current.Revision + 1})
	})
	if err != nil {
		return ThreatHypothesis{}, err
	}
	return s.Hypothesis(ctx, id)
}
func cgHypothesisReferences(ctx context.Context, tx pgx.Tx, assets, evidence []string) error {
	if len(evidence) > 32 {
		return ErrInvalid
	}
	if err := cgAssetsTx(ctx, tx, assets); err != nil {
		return err
	}
	for _, id := range evidence {
		var found string
		if err := tx.QueryRow(ctx, "SELECT id FROM cg_evidence WHERE id=$1", id).Scan(&found); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) CyberHypothesisVersions(ctx context.Context, id string) ([]json.RawMessage, error) {
	out := []json.RawMessage{}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var owned string
		if err := tx.QueryRow(ctx, "SELECT id FROM threat_hypotheses WHERE id=$1 OR ref=$1", id).Scan(&owned); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT jsonb_build_object('revision',revision,'snapshot',snapshot,'hash',content_hash,'actor',actor,'created_at',created_at) FROM cg_hypothesis_versions WHERE hypothesis_id=$1 ORDER BY revision", owned)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return err
			}
			out = append(out, json.RawMessage(raw))
		}
		return rows.Err()
	})
	return out, err
}

// ExpireHypotheses closes hypotheses past their horizon without a decision,
// so a stale forecast never reads as a current one.
func (s *Store) ExpireHypotheses(ctx context.Context) (int64, error) {
	var n int64
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, "UPDATE threat_hypotheses SET status='expired',updated_at=now() WHERE status IN ('proposed','under_review','supported') AND expires_at<now() RETURNING id")
		if e != nil {
			return e
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			ids = append(ids, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, id := range ids {
			if e = event(ctx, tx, "", "system", "hypothesis.expired", id, map[string]any{}); e != nil {
				return e
			}
		}
		n = int64(len(ids))
		return nil
	})
	return n, err
}

// OperationalRules are sentinel rules about cost, capacity and health. Their
// findings expire after a week without recurrence; security findings never do.
var OperationalRules = []string{"provider-exhausted", "retry-storm", "stale-device", "budget-exhausted", "cost-spike", "concurrency-burst", "reject-chain", "tool-call-loop", "runaway-delegation"}

// ExpireOperationalFindings resolves open operational findings not seen for
// seven days, so the security pages show what is current.
func (s *Store) ExpireOperationalFindings(ctx context.Context) (int64, error) {
	var n int64
	err := s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE security_findings SET status='resolved',updated_at=now() WHERE organization_id=jarvis_current_organization() AND status='open' AND rule=ANY($1) AND last_seen<now()-interval '7 days'`, OperationalRules)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

// cyberguardFacts adds identity, authority and honeytoken signals to a
// sentinel scan. Each row's key is stable so a finding is recorded once.
func (s *Store) cyberguardFacts(ctx context.Context, tx pgx.Tx, facts *SentinelFacts) error {
	org := OrganizationID(ctx)
	queries := []struct {
		target *[]SignalRow
		sql    string
		args   []any
	}{
		{&facts.AuthBursts, `SELECT remote_ip||':'||to_char(date_trunc('hour',last_at),'YYYY-MM-DD"T"HH24'),'address',remote_ip,'',failures::int,0,
		 failures||' refused authentications in one hour from '||remote_ip,last_at FROM jarvis_auth_failure_bursts($1)`, []any{org}},
		{&facts.TokenOrigins, `SELECT 'event:'||id,'token',record_id,'',1,0,'token used from new address '||COALESCE(data->>'remote_ip',''),created_at
		 FROM events WHERE organization_id=jarvis_current_organization() AND type='user_token.new_origin' AND created_at>now()-interval '24 hours'`, nil},
		{&facts.HoneytokenTrips, `SELECT 'event:'||id,'honeytoken',record_id,'',1,0,'decoy '||COALESCE(data->>'label','')||' used from '||COALESCE(data->>'remote_ip',''),created_at
		 FROM events WHERE organization_id=jarvis_current_organization() AND type='honeytoken.tripped' AND created_at>now()-interval '7 days'`, nil},
		{&facts.AuthorityChanges, `SELECT 'event:'||e.id,'event',e.type,'',1,0,e.type||' '||left(e.data::text,300),e.created_at FROM events e
		 WHERE e.organization_id=jarvis_current_organization() AND e.created_at>now()-interval '24 hours' AND (
		  (e.type='user.updated' AND e.data->>'role'='admin')
		  OR e.type IN ('organization.suspended','organization.reactivated','project.shared','webhook.created','mcp_server.created','mcp_server.pinned')
		  OR (e.type='settings.updated' AND (e.data->>'firewall_mode'='off' OR e.data->>'egress_enforced'='false'))
		  OR (e.type='user_token.created' AND EXISTS (SELECT 1 FROM organization_memberships m WHERE m.organization_id=e.organization_id AND m.user_id=e.data->>'user_id' AND m.role='admin')))`, nil},
		{&facts.FirewallBursts, `SELECT g||':'||to_char(date_trunc('day',max(last_seen)),'YYYY-MM-DD'),'run',g,COALESCE(max(run_id),''),count(*)::int,0,
		 count(*)||' memory-firewall interceptions in one day',max(last_seen)
		 FROM (SELECT COALESCE(run_id,subject_id) g,run_id,last_seen FROM security_findings WHERE organization_id=jarvis_current_organization() AND kind='firewall' AND last_seen>now()-interval '24 hours') f
		 GROUP BY g HAVING count(*)>=5`, nil},
	}
	for _, q := range queries {
		rows, err := tx.Query(ctx, q.sql, q.args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var r SignalRow
			if err = rows.Scan(&r.Key, &r.SubjectType, &r.SubjectID, &r.RunID, &r.Count, &r.Amount, &r.Detail, &r.At); err != nil {
				rows.Close()
				return err
			}
			*q.target = append(*q.target, r)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
	}
	return nil
}

// SecurityEvidence is the bounded package a specialist may read when it
// investigates. Everything in it was written by Rori, but some strings came
// from outside (device errors, tool names), so callers treat it as data.
func (s *Store) SecurityEvidence(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"untrusted_content": true, "as_of": time.Now().UTC()}
	counts, err := s.FindingCounts(ctx)
	if err != nil {
		return nil, err
	}
	out["finding_counts"] = counts
	findings, err := s.Findings(ctx, FindingFilter{Status: "open", Limit: 40})
	if err != nil {
		return nil, err
	}
	open := make([]map[string]any, 0, len(findings))
	for _, f := range findings {
		open = append(open, map[string]any{"ref": f.Ref, "kind": f.Kind, "rule": f.Rule, "severity": f.Severity, "title": f.Title, "subject": f.SubjectType + ":" + f.SubjectID, "occurrences": f.Occurrences, "last_seen": f.LastSeen})
	}
	out["open_findings"] = open
	incidents, err := s.Incidents(ctx)
	if err != nil {
		return nil, err
	}
	openIncidents := []map[string]any{}
	for _, i := range incidents {
		if i.Status != "resolved" && len(openIncidents) < 20 {
			openIncidents = append(openIncidents, map[string]any{"ref": i.Ref, "title": i.Title, "severity": i.Severity, "status": i.Status, "opened": i.CreatedAt})
		}
	}
	out["open_incidents"] = openIncidents
	failures, err := s.AuthFailures(ctx, 24, 200)
	if err != nil {
		return nil, err
	}
	byIP := map[string]int{}
	for _, f := range failures {
		byIP[f.RemoteIP]++
	}
	out["auth_failures_24h"] = map[string]any{"total": len(failures), "by_address": byIP}
	assets, err := s.Assets(ctx)
	if err != nil {
		return nil, err
	}
	assetRows := make([]map[string]any, 0, len(assets))
	for _, a := range assets {
		assetRows = append(assetRows, map[string]any{"ref": a.Ref, "name": a.Name, "kind": a.Kind, "exposure": a.Exposure, "version": a.Version, "telemetry": a.Telemetry, "status": a.Status})
	}
	out["assets"] = assetRows
	hypotheses, err := s.Hypotheses(ctx)
	if err != nil {
		return nil, err
	}
	hypRows := make([]map[string]any, 0, len(hypotheses))
	for _, h := range hypotheses {
		if len(hypRows) < 30 {
			hypRows = append(hypRows, map[string]any{"ref": h.Ref, "title": h.Title, "status": h.Status, "horizon_days": h.HorizonDays, "review_at": h.ReviewAt})
		}
	}
	out["threat_hypotheses"] = hypRows
	honeytokens, err := s.Honeytokens(ctx)
	if err != nil {
		return nil, err
	}
	active, tripped := 0, 0
	for _, h := range honeytokens {
		if h.RevokedAt == nil {
			active++
		}
		tripped += h.Trips
	}
	out["honeytokens"] = map[string]int{"active": active, "trips": tripped}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out["protections"] = map[string]any{"firewall_mode": settings.FirewallMode, "egress_enforced": settings.EgressEnforced}
	return out, nil
}
