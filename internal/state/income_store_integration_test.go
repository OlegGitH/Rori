package state

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"paro/internal/commerce"
	"testing"
)

func TestIntegrationIncomePaidFulfillmentAuthorityAndIsolation(t *testing.T) {
	admin, app, ctx, other, project, _ := alienIntegration(t)
	shop, e := app.ConfigureIncomeShop(ctx, project, "connect", IncomeShop{ID: ID(), CredentialID: ID(), Title: "Test shop", Origin: "http://127.0.0.1:3500"}, CredentialInput{Provider: "stripe-store", Label: "test", Ciphertext: []byte("ciphertext"), Nonce: []byte("nonce"), LastFour: "1234", KeyVersion: 1})
	if e != nil {
		t.Fatal(e)
	}
	product, e := app.CreateIncomeProduct(ctx, project, "draft", IncomeProductInput{Title: "Original product", Description: "Description", PriceGrosz: 1900, AssetName: "file.md", AssetText: "actual digital content"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.PublishIncomeProduct(ctx, project, product.ID, product.Hash, shop.ID, true); !errors.Is(e, ErrConflict) {
		t.Fatal("disabled publication", e)
	}
	shop, e = app.SetIncomeShop(ctx, project, 1, true, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.PublishIncomeProduct(ctx, project, product.ID, "wrong", shop.ID, true); !errors.Is(e, ErrConflict) {
		t.Fatal("unbound approval")
	}
	product, e = app.PublishIncomeProduct(ctx, project, product.ID, product.Hash, shop.ID, true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.PublicIncomeScope(ctx, shop.ID); e != nil {
		t.Fatal(e)
	}
	access := "private-customer-download-capability-123"
	order, _, e := app.PrepareIncomeOrder(ctx, shop, product.ID, "customer-idempotency-123", access)
	if e != nil {
		t.Fatal(e)
	}
	again, _, e := app.PrepareIncomeOrder(ctx, shop, product.ID, "customer-idempotency-123", access)
	if e != nil || again.ID != order.ID {
		t.Fatal("duplicate order", e)
	}
	if _, _, e = app.PrepareIncomeOrder(ctx, shop, product.ID, "customer-idempotency-123", access+"different"); !errors.Is(e, ErrConflict) {
		t.Fatal("capability replacement")
	}
	ev := commerce.Event{ID: "evt_paid", Type: "checkout.session.completed"}
	ev.Data.Object = commerce.Checkout{ID: "cs_test_" + order.ID, Currency: "pln", Amount: 1900, PaymentStatus: "unpaid", Metadata: map[string]string{"order_id": order.ID, "product_id": product.ID}}
	raw, _ := json.Marshal(ev)
	if e = app.ApplyIncomePayment(ctx, shop, ev, raw); e != nil {
		t.Fatal(e)
	}
	saved, _ := app.IncomeOrder(ctx, shop.ID, order.ID)
	if saved.Status == "paid" {
		t.Fatal("unpaid fulfilled")
	}
	ev.ID = "evt_wrong_amount"
	ev.Data.Object.PaymentStatus = "paid"
	ev.Data.Object.Amount = 1
	raw, _ = json.Marshal(ev)
	if e = app.ApplyIncomePayment(ctx, shop, ev, raw); e != nil {
		t.Fatal(e)
	}
	unpaid, _ := app.IncomeOrder(ctx, shop.ID, order.ID)
	if unpaid.Status == "paid" {
		t.Fatal("wrong amount fulfilled")
	}
	ev.ID = "evt_confirmed"
	ev.Data.Object.Amount = 1900
	raw, _ = json.Marshal(ev)
	for i := 0; i < 3; i++ {
		if e = app.ApplyIncomePayment(ctx, shop, ev, raw); e != nil {
			t.Fatal(e)
		}
	}
	ev.ID = "evt_late_expired"
	ev.Type = "checkout.session.expired"
	ev.Data.Object.PaymentStatus = "unpaid"
	raw, _ = json.Marshal(ev)
	if e = app.ApplyIncomePayment(ctx, shop, ev, raw); e != nil {
		t.Fatal(e)
	}
	saved, _ = app.IncomeOrder(ctx, shop.ID, order.ID)
	if saved.Status != "paid" {
		t.Fatal("late event downgraded payment")
	}
	sales, e := app.IncomeSales(ctx, project)
	if e != nil || sales["gross_paid_grosz"].(int64) != 0 || sales["test_paid_grosz"].(int64) != 1900 {
		t.Fatal("test became real revenue", sales, e)
	}
	if _, e = app.IncomeOrder(other, shop.ID, order.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal("cross tenant order", e)
	}
	if _, e = app.PublishIncomeProduct(other, project, product.ID, product.Hash, shop.ID, true); !errors.Is(e, ErrNotFound) {
		t.Fatal("cross tenant publish", e)
	}
	var n int
	admin.Pool.QueryRow(ctx, `SELECT count(*) FROM income_payment_events WHERE event_id='evt_confirmed' AND organization_id=$1`, OrganizationID(ctx)).Scan(&n)
	if n != 1 {
		t.Fatal("duplicate event", n)
	}
	if e = app.tx(ctx, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE income_products SET asset_text='tampered' WHERE id=$1`, product.ID)
		return e
	}); e == nil {
		t.Fatal("mutable purchased content")
	}
	shop, e = app.SetIncomeShop(ctx, project, shop.Version, false, false)
	if e != nil {
		t.Fatal(e)
	}
	replacement, e := app.ConfigureIncomeShop(ctx, project, "replace-with-live", IncomeShop{ID: ID(), CredentialID: ID(), Title: "Live replacement", Origin: "https://shop.example", Live: true}, CredentialInput{Provider: "stripe-store", Label: "replacement", Ciphertext: []byte("ciphertext"), Nonce: []byte("nonce"), LastFour: "5678", KeyVersion: 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = app.SetIncomeShop(ctx, project, replacement.Version, true, false); !errors.Is(e, ErrConflict) {
		t.Fatal("live authority was implicit", e)
	}
	replacement, e = app.SetIncomeShop(ctx, project, replacement.Version, true, true)
	if e != nil {
		t.Fatal(e)
	}
	foreign := commerce.Event{ID: "evt_foreign", Type: "checkout.session.completed", Live: true}
	foreign.Data.Object = commerce.Checkout{ID: "cs_foreign", Live: true, PaymentStatus: "paid", Currency: "pln", Amount: 1900, Metadata: map[string]string{"order_id": order.ID, "product_id": product.ID}}
	foreignRaw, _ := json.Marshal(foreign)
	if e = app.ApplyIncomePayment(ctx, replacement, foreign, foreignRaw); e != nil {
		t.Fatal("foreign endpoint delivery was not acknowledged", e)
	}
	if _, _, e = app.PrepareIncomeOrder(ctx, replacement, product.ID, "new-live-order-12345", access); !errors.Is(e, ErrNotFound) {
		t.Fatal("test publication carried to live", e)
	}
	if _, e = app.PublishIncomeProduct(ctx, project, product.ID, product.Hash, shop.ID, true); !errors.Is(e, ErrConflict) {
		t.Fatal("approval did not bind storefront", e)
	}
	if _, e = app.PublishIncomeProduct(ctx, project, product.ID, product.Hash, replacement.ID, true); e != nil {
		t.Fatal(e)
	}

	for _, table := range []string{"income_shops", "income_products", "income_orders", "income_payment_events", "radar_editorial_reviews"} {
		var forced bool
		if e = admin.Pool.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname=$1`, table).Scan(&forced); e != nil || !forced {
			t.Fatal("missing forced RLS", table, e)
		}
	}
}
