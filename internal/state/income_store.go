package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/url"
	"paro/internal/commerce"
	"regexp"
	"strings"
	"time"
)

type IncomeShop struct {
	RequestHash  string `json:"-"`
	ID           string `json:"id"`
	ProjectID    string `json:"project_id"`
	CredentialID string `json:"-"`
	Title        string `json:"title"`
	Origin       string `json:"origin"`
	Enabled      bool   `json:"enabled"`
	Live         bool   `json:"live"`
	LiveApproved bool   `json:"live_approved"`
	Version      int    `json:"version"`
}
type IncomeProductInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	PriceGrosz  int64  `json:"price_grosz"`
	AssetName   string `json:"asset_name"`
	AssetText   string `json:"asset_text"`
}
type IncomeProduct struct {
	PublishedShopID string `json:"published_shop_id"`
	IncomeProductInput
	ID         string     `json:"id"`
	Hash       string     `json:"content_hash"`
	Status     string     `json:"status"`
	ApprovedBy string     `json:"approved_by"`
	ApprovedAt *time.Time `json:"approved_at"`
}
type IncomeOrder struct {
	ID          string    `json:"id"`
	ShopID      string    `json:"shop_id"`
	ProductID   string    `json:"product_id"`
	AccessHash  string    `json:"-"`
	SessionID   string    `json:"session_id"`
	CheckoutURL string    `json:"checkout_url"`
	Status      string    `json:"status"`
	PriceGrosz  int64     `json:"price_grosz"`
	Live        bool      `json:"live"`
	CreatedAt   time.Time `json:"created_at"`
}

func IncomeHash(v any) string    { b := sha256.Sum256(jsonBytes(v)); return hex.EncodeToString(b[:]) }
func AccessHash(v string) string { b := sha256.Sum256([]byte(v)); return hex.EncodeToString(b[:]) }

var assetFilename = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,90}\.(txt|md|csv|json)$`)

func (in IncomeProductInput) Validate() error {
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 160 || strings.TrimSpace(in.Description) == "" || len(in.Description) > 3000 || in.PriceGrosz < 100 || in.PriceGrosz > 10000000 || !assetFilename.MatchString(in.AssetName) || strings.TrimSpace(in.AssetText) == "" || len(in.AssetText) > 48000 {
		return ErrInvalid
	}
	return nil
}
func ValidShopOrigin(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.User == nil && u.Host != "" && u.RawQuery == "" && u.Fragment == "" && (u.Path == "" || u.Path == "/") && (u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")))
}

const shopSelect = `SELECT id,project_id,credential_id,title,origin,enabled,live,live_approved,version FROM income_shops`

func scanShop(row pgx.Row) (IncomeShop, error) {
	var v IncomeShop
	e := row.Scan(&v.ID, &v.ProjectID, &v.CredentialID, &v.Title, &v.Origin, &v.Enabled, &v.Live, &v.LiveApproved, &v.Version)
	return v, normalize(e)
}
func (s *Store) IncomeShop(ctx context.Context, project string) (IncomeShop, error) {
	var v IncomeShop
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		v, e = scanShop(tx.QueryRow(ctx, shopSelect+` WHERE project_id=$1 ORDER BY created_at DESC,id DESC LIMIT 1`, project))
		return e
	})
	return v, e
}
func (s *Store) IncomeShopByID(ctx context.Context, id string) (IncomeShop, error) {
	var v IncomeShop
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		v, e = scanShop(tx.QueryRow(ctx, shopSelect+` WHERE id=$1`, id))
		return e
	})
	return v, e
}

// Configure creates the encrypted credential and shop atomically. Key rotation is
// explicit: this immutable connection cannot be silently replaced by a retry.
func (s *Store) ConfigureIncomeShop(ctx context.Context, project, key string, shop IncomeShop, c CredentialInput) (IncomeShop, error) {
	if key == "" || len(key) > 128 || !ValidShopOrigin(shop.Origin) || strings.TrimSpace(shop.Title) == "" || len(shop.Title) > 160 || validateCredential(c) != nil || c.Provider != "stripe-store" {
		return IncomeShop{}, ErrInvalid
	}
	var out IncomeShop
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if e := scienceProject(ctx, tx, project); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, OrganizationID(ctx)+":income-shop:"+project); e != nil {
			return e
		}
		var priorID, priorHash string
		e := tx.QueryRow(ctx, `SELECT id,request_hash FROM income_shops WHERE project_id=$1 AND operation_key=$2`, project, key).Scan(&priorID, &priorHash)
		if e == nil {
			if priorHash != shop.RequestHash {
				return ErrConflict
			}
			out, e = scanShop(tx.QueryRow(ctx, shopSelect+` WHERE id=$1`, priorID))
			return e
		}
		if e != pgx.ErrNoRows {
			return e
		}
		var enabled bool
		var n int
		if e = tx.QueryRow(ctx, `SELECT COALESCE(bool_or(enabled),false),count(*) FROM income_shops WHERE project_id=$1`, project).Scan(&enabled, &n); e != nil {
			return e
		}
		if enabled || n >= 20 {
			return fmt.Errorf("%w: disable the current storefront before creating a replacement (maximum 20 connections)", ErrConflict)
		}

		if _, e := tx.Exec(ctx, `INSERT INTO provider_credentials(id,provider,label,ciphertext,nonce,last_four,key_version) VALUES($1,$2,$3,$4,$5,$6,$7)`, shop.CredentialID, c.Provider, c.Label, c.Ciphertext, c.Nonce, c.LastFour, c.KeyVersion); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO income_shops(id,project_id,credential_id,title,origin,live,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, shop.ID, project, shop.CredentialID, shop.Title, strings.TrimRight(shop.Origin, "/"), shop.Live, key, shop.RequestHash); e != nil {
			return e
		}
		if e := event(ctx, tx, "", "user", "income.storefront.configured", shop.ID, map[string]any{"project_id": project, "live": shop.Live, "enabled": false}); e != nil {
			return e
		}
		out, e = scanShop(tx.QueryRow(ctx, shopSelect+` WHERE id=$1`, shop.ID))
		return e
	})
	return out, normalize(e)
}
func (s *Store) SetIncomeShop(ctx context.Context, project string, version int, enabled, liveApproved bool) (IncomeShop, error) {
	var out IncomeShop
	e := s.tx(ctx, func(tx pgx.Tx) error {
		old, e := scanShop(tx.QueryRow(ctx, shopSelect+` WHERE project_id=$1 ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, project))
		if e != nil {
			return e
		}
		if old.Version != version {
			return ErrConflict
		}
		if enabled && old.Live && !liveApproved {
			return fmt.Errorf("%w: explicit live-payment approval required", ErrConflict)
		}
		_, e = tx.Exec(ctx, `UPDATE income_shops SET enabled=$2,live_approved=$3,version=version+1 WHERE id=$1`, old.ID, enabled, liveApproved)
		if e != nil {
			return e
		}
		if e = event(ctx, tx, "", "user", "income.storefront.authority", old.ID, map[string]any{"enabled": enabled, "live_approved": liveApproved}); e != nil {
			return e
		}
		out, e = scanShop(tx.QueryRow(ctx, shopSelect+` WHERE id=$1`, old.ID))
		return e
	})
	return out, normalize(e)
}

const productSelect = `SELECT id,title,description,price_grosz,asset_name,asset_text,content_hash,status,COALESCE(approved_by,''),approved_at,COALESCE(published_shop_id,'') FROM income_products`

func scanProduct(row pgx.Row) (IncomeProduct, error) {
	var p IncomeProduct
	e := row.Scan(&p.ID, &p.Title, &p.Description, &p.PriceGrosz, &p.AssetName, &p.AssetText, &p.Hash, &p.Status, &p.ApprovedBy, &p.ApprovedAt, &p.PublishedShopID)
	return p, normalize(e)
}
func (s *Store) CreateIncomeProduct(ctx context.Context, project, key string, in IncomeProductInput) (IncomeProduct, error) {
	var out IncomeProduct
	if in.Validate() != nil || key == "" || len(key) > 128 {
		return out, ErrInvalid
	}
	hash := IncomeHash(in)
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if e := scienceProject(ctx, tx, project); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, OrganizationID(ctx)+":income-product:"+project+":"+key); e != nil {
			return e
		}
		var old string
		e := tx.QueryRow(ctx, `SELECT request_hash FROM income_products WHERE project_id=$1 AND operation_key=$2`, project, key).Scan(&old)
		if e == nil {
			if old != hash {
				return ErrConflict
			}
			out, e = scanProduct(tx.QueryRow(ctx, productSelect+` WHERE project_id=$1 AND operation_key=$2`, project, key))
			return e
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id := ID()
		_, e = tx.Exec(ctx, `INSERT INTO income_products(id,project_id,title,description,price_grosz,asset_name,asset_text,content_hash,operation_key,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$8)`, id, project, in.Title, in.Description, in.PriceGrosz, in.AssetName, in.AssetText, hash, key)
		if e != nil {
			return e
		}
		if e = event(ctx, tx, "", "user", "income.product.prepared", id, map[string]any{"project_id": project, "content_hash": hash}); e != nil {
			return e
		}
		out, e = scanProduct(tx.QueryRow(ctx, productSelect+` WHERE id=$1`, id))
		return e
	})
	return out, normalize(e)
}
func (s *Store) IncomeProducts(ctx context.Context, project string) ([]IncomeProduct, error) {
	out := []IncomeProduct{}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if e := scienceProject(ctx, tx, project); e != nil {
			return e
		}
		rows, e := tx.Query(ctx, productSelect+` WHERE project_id=$1 ORDER BY created_at DESC,id LIMIT 200`, project)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			p, e := scanProduct(rows)
			if e != nil {
				return e
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, normalize(e)
}
func (s *Store) PublishIncomeProduct(ctx context.Context, project, id, hash, expectedShop string, publish bool) (IncomeProduct, error) {
	var out IncomeProduct
	e := s.tx(ctx, func(tx pgx.Tx) error {
		p, e := scanProduct(tx.QueryRow(ctx, productSelect+` WHERE project_id=$1 AND id=$2 FOR UPDATE`, project, id))
		if e != nil {
			return e
		}
		if p.Hash != hash || expectedShop == "" {
			return ErrConflict
		}
		if !publish && (p.PublishedShopID == "" || p.PublishedShopID != expectedShop) {
			return ErrConflict
		}
		shopID := p.PublishedShopID
		status := "withdrawn"
		if publish {
			status = "published"
			shop, e := scanShop(tx.QueryRow(ctx, shopSelect+` WHERE project_id=$1 ORDER BY created_at DESC,id DESC LIMIT 1`, project))
			if e != nil {
				return e
			}
			if shop.ID != expectedShop {
				return ErrConflict
			}
			shopID = shop.ID
			if !shop.Enabled || (shop.Live && !shop.LiveApproved) {
				return fmt.Errorf("%w: enable the approved storefront first", ErrConflict)
			}
		}
		if p.Status == status && p.PublishedShopID == shopID {
			out = p
			return nil
		}
		if _, e = tx.Exec(ctx, `UPDATE income_products SET status=$2,approved_by=$3,approved_at=now(),published_shop_id=$4 WHERE id=$1`, id, status, auditActor(ctx, "user"), shopID); e != nil {
			return e
		}
		if e = event(ctx, tx, "", "user", "income.product."+status, id, map[string]any{"content_hash": hash, "project_id": project, "shop_id": shopID}); e != nil {
			return e
		}
		out, e = scanProduct(tx.QueryRow(ctx, productSelect+` WHERE id=$1`, id))
		return e
	})
	return out, normalize(e)
}
func (s *Store) PublicIncomeScope(ctx context.Context, shop string) (context.Context, error) {
	if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(shop) {
		return ctx, ErrNotFound
	}
	var org string
	e := s.Pool.QueryRow(ctx, `SELECT organization_id FROM jarvis_income_shop_scope($1)`, shop).Scan(&org)
	if e != nil {
		return ctx, normalize(e)
	}
	return WithActor(WithOrganization(ctx, org), "storefront:customer"), nil
}

const orderSelect = `SELECT id,shop_id,product_id,access_hash,COALESCE(session_id,''),checkout_url,status,price_grosz,live,created_at FROM income_orders`

func scanOrder(row pgx.Row) (IncomeOrder, error) {
	var o IncomeOrder
	e := row.Scan(&o.ID, &o.ShopID, &o.ProductID, &o.AccessHash, &o.SessionID, &o.CheckoutURL, &o.Status, &o.PriceGrosz, &o.Live, &o.CreatedAt)
	return o, normalize(e)
}
func (s *Store) IncomeOrder(ctx context.Context, shop, id string) (IncomeOrder, error) {
	var out IncomeOrder
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		out, e = scanOrder(tx.QueryRow(ctx, orderSelect+` WHERE shop_id=$1 AND id=$2`, shop, id))
		return e
	})
	return out, e
}
func (s *Store) PrepareIncomeOrder(ctx context.Context, shop IncomeShop, product, key, access string) (IncomeOrder, IncomeProduct, error) {
	var out IncomeOrder
	var p IncomeProduct
	if len(key) < 16 || len(key) > 128 || len(access) < 32 || len(access) > 128 {
		return out, p, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		current, e := scanShop(tx.QueryRow(ctx, shopSelect+` WHERE id=$1 FOR SHARE`, shop.ID))
		if e != nil {
			return e
		}
		if !current.Enabled || (current.Live && !current.LiveApproved) {
			return ErrNotFound
		}
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, shop.ID+":"+key); e != nil {
			return e
		}
		p, e = scanProduct(tx.QueryRow(ctx, productSelect+` WHERE project_id=$1 AND id=$2`, current.ProjectID, product))
		if e != nil {
			return e
		}
		old, e := scanOrder(tx.QueryRow(ctx, orderSelect+` WHERE shop_id=$1 AND operation_key=$2`, shop.ID, key))
		if e == nil {
			if old.ProductID != product || old.AccessHash != AccessHash(access) {
				return ErrConflict
			}
			out = old
			return nil
		}
		if e != ErrNotFound {
			return e
		}
		if p.Status != "published" || p.PublishedShopID != shop.ID {
			return ErrNotFound
		}
		id := ID()
		_, e = tx.Exec(ctx, `INSERT INTO income_orders(id,project_id,shop_id,product_id,operation_key,access_hash,price_grosz,live) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, current.ProjectID, shop.ID, product, key, AccessHash(access), p.PriceGrosz, current.Live)
		if e != nil {
			return e
		}
		if e = event(ctx, tx, "", "storefront", "income.order.created", id, map[string]any{"shop_id": shop.ID, "product_id": product, "live": current.Live}); e != nil {
			return e
		}
		out, e = scanOrder(tx.QueryRow(ctx, orderSelect+` WHERE id=$1`, id))
		return e
	})
	return out, p, normalize(e)
}
func (s *Store) AttachIncomeCheckout(ctx context.Context, order string, c commerce.Checkout) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		old, e := scanOrder(tx.QueryRow(ctx, orderSelect+` WHERE id=$1 FOR UPDATE`, order))
		if e != nil {
			return e
		}
		if old.SessionID != "" && old.SessionID != c.ID {
			return ErrConflict
		}
		if old.CheckoutURL != "" {
			if old.CheckoutURL == c.URL {
				return nil
			}
			return ErrConflict
		}

		if old.Live != c.Live {
			return ErrConflict
		}
		_, e = tx.Exec(ctx, `UPDATE income_orders SET session_id=$2,checkout_url=$3 WHERE id=$1`, order, c.ID, c.URL)
		if e != nil {
			return e
		}
		return event(ctx, tx, "", "stripe", "income.checkout.attached", order, map[string]any{"session_id": c.ID, "live": c.Live})
	})
}

// ApplyIncomePayment never trusts a redirect or client-supplied amount. Events
// and paid state commit together; paid state cannot be downgraded by older events.
func (s *Store) ApplyIncomePayment(ctx context.Context, shop IncomeShop, ev commerce.Event, body []byte) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if ev.ID == "" || len(ev.ID) > 128 {
			return ErrInvalid
		}
		hash := AccessHash(string(body))
		if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, shop.ID+":"+ev.ID); e != nil {
			return e
		}
		var old string
		e := tx.QueryRow(ctx, `SELECT request_hash FROM income_payment_events WHERE event_id=$1 AND shop_id=$2`, ev.ID, shop.ID).Scan(&old)
		if e == nil {
			if old == hash {
				return nil
			}
			return ErrConflict
		}
		if e != pgx.ErrNoRows {
			return e
		}
		outcome := "ignored"
		c := ev.Data.Object
		if ev.Live != shop.Live {
			outcome = "ignored_mode"
		} else if ev.Type == "checkout.session.completed" || ev.Type == "checkout.session.async_payment_succeeded" || ev.Type == "checkout.session.expired" || ev.Type == "checkout.session.async_payment_failed" {
			o, err := scanOrder(tx.QueryRow(ctx, orderSelect+` WHERE shop_id=$1 AND id=$2 FOR UPDATE`, shop.ID, c.Metadata["order_id"]))
			if err == ErrNotFound {
				outcome = "foreign_order"
			} else if err != nil {
				return err
			} else if !strings.HasPrefix(c.ID, "cs_") || (o.SessionID != "" && o.SessionID != c.ID) || c.Live != o.Live || c.Currency != "pln" || c.Amount != o.PriceGrosz || c.Metadata["product_id"] != o.ProductID {
				outcome = "rejected_mismatch"
				if e = event(ctx, tx, "", "stripe", "income.payment.rejected", o.ID, map[string]any{"event_id": ev.ID, "shop_id": shop.ID}); e != nil {
					return e
				}
			} else {
				outcome = o.Status
				if c.PaymentStatus == "paid" && (ev.Type == "checkout.session.completed" || ev.Type == "checkout.session.async_payment_succeeded") {
					outcome = "paid"
				} else if o.Status != "paid" && ev.Type == "checkout.session.expired" {
					outcome = "expired"
				} else if o.Status != "paid" && ev.Type == "checkout.session.async_payment_failed" {
					outcome = "failed"
				}
				if _, e = tx.Exec(ctx, `UPDATE income_orders SET status=$2,session_id=COALESCE(session_id,$3),paid_at=CASE WHEN $2='paid' THEN COALESCE(paid_at,now()) ELSE paid_at END WHERE id=$1`, o.ID, outcome, c.ID); e != nil {
					return e
				}
				if e = event(ctx, tx, "", "stripe", "income.payment."+outcome, o.ID, map[string]any{"event_id": ev.ID, "live": o.Live, "price_grosz": o.PriceGrosz}); e != nil {
					return e
				}
			}
		}

		_, e = tx.Exec(ctx, `INSERT INTO income_payment_events(event_id,shop_id,request_hash,outcome) VALUES($1,$2,$3,$4)`, ev.ID, shop.ID, hash, outcome)
		return e
	})
}
func (s *Store) IncomeSales(ctx context.Context, project string) (map[string]any, error) {
	out := map[string]any{}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var live, test int64
		var count, testCount int
		e := tx.QueryRow(ctx, `SELECT COALESCE(sum(o.price_grosz) FILTER(WHERE o.live),0),COALESCE(sum(o.price_grosz) FILTER(WHERE NOT o.live),0),count(*) FILTER(WHERE o.live),count(*) FILTER(WHERE NOT o.live) FROM income_orders o JOIN income_shops s ON s.id=o.shop_id AND s.organization_id=o.organization_id WHERE s.project_id=$1 AND o.status='paid'`, project).Scan(&live, &test, &count, &testCount)
		out = map[string]any{"gross_paid_grosz": live, "live_orders": count, "test_paid_grosz": test, "test_orders": testCount, "currency": "pln", "basis": "gross verified payments before refunds, fees, tax and payouts"}
		return e
	})
	return out, e
}
func DecodeStripeKeys(raw string) (commerce.Keys, error) {
	var keys commerce.Keys
	if json.Unmarshal([]byte(raw), &keys) != nil || !keys.Valid() {
		return keys, ErrInvalid
	}
	return keys, nil
}

func (s *Store) IncomeProduct(ctx context.Context, project, id string) (IncomeProduct, error) {
	var p IncomeProduct
	e := s.tx(ctx, func(tx pgx.Tx) error {
		var e error
		p, e = scanProduct(tx.QueryRow(ctx, productSelect+` WHERE project_id=$1 AND id=$2`, project, id))
		return e
	})
	return p, e
}
