package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"paro/internal/commerce"
	"paro/internal/state"
	"strings"
	"testing"
	"time"
)

func TestIntegrationIncomeStoreCheckoutWebhookAndPrivateDownload(t *testing.T) {
	var application *Server
	requests := 0
	server, token := integrationServer(t, func(s *Server) {
		application = s
		s.IncomeCheckout = func(ctx context.Context, k commerce.Keys, in commerce.CheckoutInput) (commerce.Checkout, error) {
			requests++
			if strings.Contains(in.SuccessURL, "access=") {
				t.Fatal("download capability leaked to Stripe")
			}
			if in.Amount != 4900 || in.Title != "Original workbook" {
				t.Fatal("client changed merchant price")
			}
			return commerce.Checkout{ID: "cs_test_" + in.OrderID, URL: "https://checkout.stripe.com/c/pay/" + in.OrderID}, nil
		}
	})
	status, project := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "Commerce integration " + state.ID()}, nil)
	if status != 201 {
		t.Fatal(status)
	}
	id := project["id"].(string)
	base := "/v1/projects/" + id + "/income"
	key := "sk_test_test_credentials_not_real_12345"
	signing := "whsec_test_webhook_not_real_12345"
	body := map[string]any{"title": "Original workbook store", "origin": "http://127.0.0.1:3500", "secret_key": key, "webhook_secret": signing}
	status, shop := call(t, server.URL, token, "POST", base+"/storefront", body, map[string]string{"Idempotency-Key": "configure"})
	if status != 201 {
		t.Fatal("configure", status, shop)
	}
	shopID := shop["id"].(string)
	raw, _ := json.Marshal(shop)
	if bytes.Contains(raw, []byte(key)) || shop["credential_id"] != nil {
		t.Fatal("credential leak")
	}
	status, again := call(t, server.URL, token, "POST", base+"/storefront", body, map[string]string{"Idempotency-Key": "configure"})
	if status != 201 || again["id"] != shopID {
		t.Fatal("configuration retry duplicated", status, again)
	}
	body["secret_key"] = "sk_test_different_not_real_12345"
	status, _ = call(t, server.URL, token, "POST", base+"/storefront", body, map[string]string{"Idempotency-Key": "configure"})
	if status != 409 {
		t.Fatal("changed key accepted on retry")
	}
	body["secret_key"] = key
	status, product := call(t, server.URL, token, "POST", base+"/products", state.IncomeProductInput{Title: "Original workbook", Description: "A reviewed original workbook", PriceGrosz: 4900, AssetName: "workbook.md", AssetText: "Private paid product content"}, map[string]string{"Idempotency-Key": "product"})
	if status != 201 {
		t.Fatal(status, product)
	}
	productID := product["id"].(string)
	public := "/v1/storefront/" + shopID
	status, _ = call(t, server.URL, "", "GET", public, nil, nil)
	if status != 404 {
		t.Fatal("disabled storefront public", status)
	}
	status, _ = call(t, server.URL, token, "POST", base+"/storefront/state", map[string]any{"version": 1, "enabled": true}, nil)
	if status != 200 {
		t.Fatal("enable", status)
	}
	status, _ = call(t, server.URL, token, "POST", base+"/products/"+productID+"/publish", map[string]any{"content_hash": product["content_hash"], "shop_id": shopID, "publish": true}, nil)
	if status != 200 {
		t.Fatal("publish", status)
	}
	status, catalog := call(t, server.URL, "", "GET", public, nil, nil)
	raw, _ = json.Marshal(catalog)
	if status != 200 || bytes.Contains(raw, []byte("Private paid product content")) || bytes.Contains(raw, []byte(key)) {
		t.Fatal("public projection leak", status)
	}
	access := strings.Repeat("a", 40)
	status, checkout := call(t, server.URL, "", "POST", public+"/checkout", map[string]any{"product_id": productID, "access": access}, map[string]string{"Idempotency-Key": "test-order-000000000000"})
	if status != 200 {
		t.Fatal("checkout", status, checkout)
	}
	orderID := checkout["order_id"].(string)
	call(t, server.URL, "", "POST", public+"/checkout", map[string]any{"product_id": productID, "access": access}, map[string]string{"Idempotency-Key": "test-order-000000000000"})
	if requests != 1 {
		t.Fatal("duplicate provider request", requests)
	}
	download := server.URL + public + "/orders/" + orderID + "/download"
	downloadAccess := access
	checkDownload := func(want int) string {
		t.Helper()
		request, _ := http.NewRequest("GET", download, nil)
		request.Header.Set("X-Income-Download", downloadAccess)
		r, e := http.DefaultClient.Do(request)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != want {
			t.Fatalf("download status %d want %d", r.StatusCode, want)
		}
		return string(b)
	}
	checkDownload(409)
	ev := commerce.Event{ID: "evt_integration_" + orderID, Type: "checkout.session.completed"}
	ev.Data.Object = commerce.Checkout{ID: "cs_test_" + orderID, PaymentStatus: "paid", Amount: 4900, Currency: "pln", Metadata: map[string]string{"order_id": orderID, "product_id": productID}}
	eventBody, _ := json.Marshal(ev)
	sign := func(raw []byte) string {
		ts := time.Now().Unix()
		h := hmac.New(sha256.New, []byte(signing))
		fmt.Fprintf(h, "%d.", ts)
		h.Write(raw)
		return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(h.Sum(nil)))
	}
	send := func(signature string, want int) {
		t.Helper()
		r, _ := http.NewRequest("POST", server.URL+public+"/webhook", bytes.NewReader(eventBody))
		r.Header.Set("Stripe-Signature", signature)
		res, e := http.DefaultClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatal("webhook", res.StatusCode)
		}
	}
	send("forged", 400)
	checkDownload(409)
	send(sign(eventBody), 200)
	send(sign(eventBody), 200)
	if checkDownload(200) != "Private paid product content" {
		t.Fatal("incorrect fulfillment")
	}
	downloadAccess = "wrong-access-token-123456789012345"
	checkDownload(404)
	downloadAccess = access
	shopSaved, e := application.Store.IncomeShop(t.Context(), id)
	if e != nil {
		t.Fatal(e)
	}
	call(t, server.URL, token, "POST", base+"/storefront/state", map[string]any{"version": shopSaved.Version, "enabled": false}, nil)
	checkDownload(200)
	send(sign(eventBody), 200)
	status, _ = call(t, server.URL, "", "POST", public+"/checkout", map[string]any{"product_id": productID, "access": access}, map[string]string{"Idempotency-Key": "test-order-111111111111"})
	if status != 404 {
		t.Fatal("disabled shop accepted new order")
	}
	merchant, e := application.Store.IncomeShop(t.Context(), id)
	if e != nil {
		t.Fatal(e)
	}
	for suffix, payload := range map[string]map[string]any{"/test": {"model": "not-a-model"}, "/rotate": {"secret": "not-a-merchant-connection"}} {
		code, _ := call(t, server.URL, token, "POST", "/v1/vault/credentials/"+merchant.CredentialID+suffix, payload, nil)
		if code != 409 {
			t.Fatal("merchant secret entered generic model operations", suffix, code)
		}
	}
	// A service token or guest must not adopt a publication.
	r := httptest.NewRequest("POST", base+"/products/"+productID+"/publish", strings.NewReader(`{}`))
	r = r.WithContext(context.WithValue(r.Context(), principalKey{}, principal{AuthMethod: "service_token"}))
	w := httptest.NewRecorder()
	application.publishIncomeProduct(w, r)
	if w.Code != 403 {
		t.Fatal("automation adopted publication")
	}
}
