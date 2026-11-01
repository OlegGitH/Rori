package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"paro/internal/commerce"
	"paro/internal/egress"
	"paro/internal/state"
	"strings"
	"time"
)

func humanProductOperator(p principal) bool {
	if (p.Role != "admin" && p.Role != "operator") || !hasPermission(p, "write") {
		return false
	}
	switch p.AuthMethod {
	case "bootstrap_token", "personal_token", "workos_session":
		return true
	default:
		return false
	}
}
func (s *Server) incomeStore(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("id")
	if _, e := s.Store.Project(r.Context(), project); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	shop, e := s.Store.IncomeShop(r.Context(), project)
	var saved *state.IncomeShop
	if e == nil {
		saved = &shop
	} else if !errors.Is(e, state.ErrNotFound) {
		s.respond(w, r, nil, e, 0)
		return
	}
	products, e := s.Store.IncomeProducts(r.Context(), project)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	sales, e := s.Store.IncomeSales(r.Context(), project)
	s.respond(w, r, map[string]any{"shop": saved, "products": products, "sales": sales}, e, 200)
}
func (s *Server) configureIncomeStore(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if !humanProductOperator(p) || !hasPermission(p, "credentials:manage") {
		write(w, 403, map[string]string{"error": "An administrator must configure Stripe."})
		return
	}
	if s.Vault == nil {
		write(w, 503, map[string]string{"error": "Credential vault unavailable."})
		return
	}
	var in struct {
		ShopID string `json:"shop_id"`
		Title  string `json:"title"`
		Origin string `json:"origin"`
		commerce.Keys
	}
	if decode(w, r, &in) != nil || !in.Keys.Valid() {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	shopID := in.ShopID
	if shopID == "" {
		shopID = state.ID()
	} else if len(shopID) != 32 || strings.Trim(shopID, "0123456789abcdef") != "" {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	shop := state.IncomeShop{ID: shopID, CredentialID: state.ID(), Title: in.Title, Origin: in.Origin, Live: in.Keys.Live(), RequestHash: state.IncomeHash(map[string]any{"shop_id": in.ShopID, "title": in.Title, "origin": in.Origin, "live": in.Keys.Live()})}
	raw, _ := json.Marshal(in.Keys)
	sealed, nonce, e := s.Vault.Seal(shop.CredentialID, "stripe-store", string(raw))
	if e != nil {
		write(w, 503, map[string]string{"error": "Credential encryption unavailable."})
		return
	}
	out, e := s.Store.ConfigureIncomeShop(r.Context(), r.PathValue("id"), r.Header.Get("Idempotency-Key"), shop, state.CredentialInput{Provider: "stripe-store", Label: "IncomeManager Stripe " + shop.ID, Ciphertext: sealed, Nonce: nonce, LastFour: lastFour(in.SecretKey), KeyVersion: s.Vault.Version()})
	if e == nil {
		saved, err := s.stripeKeys(r.Context(), out)
		if err != nil {
			write(w, 503, map[string]string{"error": "Could not verify the saved encrypted connection."})
			return
		}
		if subtle.ConstantTimeCompare([]byte(saved.SecretKey), []byte(in.SecretKey)) != 1 || subtle.ConstantTimeCompare([]byte(saved.WebhookSecret), []byte(in.WebhookSecret)) != 1 {
			s.respond(w, r, nil, state.ErrConflict, 0)
			return
		}
	}
	s.respond(w, r, out, e, 201)
}
func (s *Server) setIncomeStore(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if !humanProductOperator(p) || p.Role != "admin" || !hasPermission(p, "admin") {
		write(w, 403, map[string]string{"error": "An administrator must enable storefront payment authority."})
		return
	}
	var in struct {
		Version      int  `json:"version"`
		Enabled      bool `json:"enabled"`
		LiveApproved bool `json:"live_approved"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	out, e := s.Store.SetIncomeShop(r.Context(), r.PathValue("id"), in.Version, in.Enabled, in.LiveApproved)
	s.respond(w, r, out, e, 200)
}
func (s *Server) createIncomeProduct(w http.ResponseWriter, r *http.Request) {
	var in state.IncomeProductInput
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	out, e := s.Store.CreateIncomeProduct(r.Context(), r.PathValue("id"), r.Header.Get("Idempotency-Key"), in)
	s.respond(w, r, out, e, 201)
}
func (s *Server) publishIncomeProduct(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if !humanProductOperator(p) {
		write(w, 403, map[string]string{"error": "Product publication requires a human operator."})
		return
	}
	var in struct {
		Hash    string `json:"content_hash"`
		ShopID  string `json:"shop_id"`
		Publish bool   `json:"publish"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	out, e := s.Store.PublishIncomeProduct(r.Context(), r.PathValue("id"), r.PathValue("product"), in.Hash, in.ShopID, in.Publish)
	s.respond(w, r, out, e, 200)
}
func (s *Server) publicIncomeContext(w http.ResponseWriter, r *http.Request) (context.Context, state.IncomeShop, bool) {
	ctx, e := s.Store.PublicIncomeScope(r.Context(), r.PathValue("shop"))
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return ctx, state.IncomeShop{}, false
	}
	shop, e := s.Store.IncomeShopByID(ctx, r.PathValue("shop"))
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return ctx, shop, false
	}
	return ctx, shop, true
}
func (s *Server) publicIncomeStore(w http.ResponseWriter, r *http.Request) {
	ctx, shop, ok := s.publicIncomeContext(w, r)
	if !ok {
		return
	}
	if !shop.Enabled {
		s.respond(w, r, nil, state.ErrNotFound, 0)
		return
	}
	products, e := s.Store.IncomeProducts(ctx, shop.ProjectID)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	items := []map[string]any{}
	for _, p := range products {
		if p.Status == "published" && p.PublishedShopID == shop.ID {
			items = append(items, map[string]any{"id": p.ID, "title": p.Title, "description": p.Description, "price_grosz": p.PriceGrosz, "asset_name": p.AssetName})
		}
	}
	write(w, 200, map[string]any{"id": shop.ID, "title": shop.Title, "live": shop.Live, "products": items})
}
func (s *Server) stripeKeys(ctx context.Context, shop state.IncomeShop) (commerce.Keys, error) {
	if s.Vault == nil {
		return commerce.Keys{}, errors.New("vault unavailable")
	}
	c, e := s.Store.CredentialForTest(ctx, shop.CredentialID)
	if e != nil {
		return commerce.Keys{}, e
	}
	if c.Provider != "stripe-store" {
		return commerce.Keys{}, state.ErrInvalid
	}
	raw, e := s.Vault.Open(c.ID, c.Provider, c.Ciphertext, c.Nonce)
	if e != nil {
		return commerce.Keys{}, e
	}
	return state.DecodeStripeKeys(raw)
}
func (s *Server) publicIncomeCheckout(w http.ResponseWriter, r *http.Request) {
	ctx, shop, ok := s.publicIncomeContext(w, r)
	if !ok {
		return
	}
	var in struct {
		ProductID string `json:"product_id"`
		Access    string `json:"access"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	order, p, e := s.Store.PrepareIncomeOrder(ctx, shop, in.ProductID, r.Header.Get("Idempotency-Key"), in.Access)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if order.CheckoutURL != "" {
		write(w, 200, map[string]any{"order_id": order.ID, "url": order.CheckoutURL})
		return
	}
	keys, e := s.stripeKeys(ctx, shop)
	if e != nil {
		write(w, 503, map[string]string{"error": "Storefront credentials unavailable."})
		return
	}
	success := shop.Origin + "/shop/" + shop.ID + "/orders/" + order.ID
	call, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client := egress.Client(s.HTTPClient, s.Store, s.EgressOptions)
	client.Timeout = 15 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer client.CloseIdleConnections()
	create := s.IncomeCheckout
	if create == nil {
		create = (commerce.Client{HTTP: client}).Create
	}
	checkout, e := create(call, keys, commerce.CheckoutInput{OrderID: order.ID, ProductID: p.ID, Title: p.Title, Amount: p.PriceGrosz, SuccessURL: success, CancelURL: shop.Origin + "/shop/" + shop.ID})
	if e != nil {
		write(w, 503, map[string]string{"error": commerce.ErrProvider.Error()})
		return
	}
	e = s.Store.AttachIncomeCheckout(ctx, order.ID, checkout)
	s.respond(w, r, map[string]any{"order_id": order.ID, "url": checkout.URL}, e, 200)
}
func (s *Server) publicIncomeWebhook(w http.ResponseWriter, r *http.Request) {
	ctx, shop, ok := s.publicIncomeContext(w, r)
	if !ok {
		return
	}
	keys, e := s.stripeKeys(ctx, shop)
	if e != nil {
		write(w, 503, map[string]string{"error": "Storefront credentials unavailable."})
		return
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 128*1024))
	if e != nil || commerce.Verify(body, r.Header.Get("Stripe-Signature"), keys.WebhookSecret, time.Now()) != nil {
		write(w, 400, map[string]string{"error": "Invalid Stripe signature."})
		return
	}
	var ev commerce.Event
	if json.Unmarshal(body, &ev) != nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	e = s.Store.ApplyIncomePayment(ctx, shop, ev, body)
	s.respond(w, r, map[string]bool{"received": true}, e, 200)
}
func (s *Server) publicIncomeDownload(w http.ResponseWriter, r *http.Request) {
	ctx, shop, ok := s.publicIncomeContext(w, r)
	if !ok {
		return
	}
	order, e := s.Store.IncomeOrder(ctx, shop.ID, r.PathValue("order"))
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	access := r.Header.Get("X-Income-Download")
	if len(access) < 32 || len(access) > 128 || subtle.ConstantTimeCompare([]byte(order.AccessHash), []byte(state.AccessHash(access))) != 1 || time.Since(order.CreatedAt) > 7*24*time.Hour {
		write(w, 404, map[string]string{"error": "Download not found or link expired."})
		return
	}
	if order.Status != "paid" {
		write(w, 409, map[string]string{"error": "Payment has not been verified. Wait for the signed payment event and retry."})
		return
	}
	p, e := s.Store.IncomeProduct(ctx, shop.ProjectID, order.ProductID)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+p.AssetName+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Write([]byte(p.AssetText))
}
