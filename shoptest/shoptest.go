// Package shoptest is a Shop in memory with the storefront API, to test a
// storefront without a network. It sells the Toolbox (three packages by
// the month or the year, and a year of Gratis) and a licence paid once,
// takes an order, and pays it when the test says so (Pay) or when a
// browser opens the payment page. Its answers follow the same contract
// (openapi.json) as Shop's; its messages are in English.
//
//	srv := shoptest.New()
//	defer srv.Close()
//
//	client := srv.Client()
//	started, _ := client.CreateOrder(ctx, order)
//	srv.Pay(started.Order)
package shoptest

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	shop "github.com/savage-software-com/toolbox-shop-go"
)

// The keys of the channel of a Server: made up, for tests only.
const (
	SecretKey = "shop_sk_test_0000000000000000000000000000000000000" //nolint:gosec // not a real key
	PublicKey = "shop_pk_test_0000000000000000000000000000000000000"
)

// Server is a Shop in memory. Change its fields before the first request.
type Server struct {
	*httptest.Server

	// Channel is the channel of the keys.
	Channel shop.Channel
	// Origins are the sites the public key works from.
	Origins []string
	// Offers is what the channel sells.
	Offers []shop.Offer
	// Discounts are the discount codes, with their percentage off.
	Discounts map[string]int
	// DoesNotFit has a change to a product refused, with these misfits.
	DoesNotFit map[string][]string
	// Now is the time of the Server.
	Now func() time.Time

	mu        sync.Mutex
	orders    map[string]*order
	customers map[string]*customer
	codes     map[string]string // code of a sign-in link → e-mail address
	sessions  map[string]string // session → e-mail address
	sent      map[string]string // e-mail address → its last code
	next      int
}

type order struct {
	input   shop.OrderInput
	offer   shop.Offer
	state   shop.OrderState
	created time.Time
}

type customer struct {
	info          shop.Customer
	subscriptions []*shop.Subscription
	purchases     []*shop.Purchase
	invoices      []shop.Invoice
}

// New is a Server that is running; Close it at the end.
func New() *Server {
	s := &Server{
		Channel: shop.Channel{
			Slug: "savage-software-com", Name: "savage-software.com", Website: "https://savage-software.test",
			TermsURL: "https://savage-software.test/terms", Selling: true,
		},
		Origins:   []string{"https://savage-software.test"},
		Offers:    Toolbox(),
		Discounts: map[string]int{"WELCOME10": 10},
		Now:       time.Now,
		orders:    map[string]*order{}, customers: map[string]*customer{}, codes: map[string]string{},
		sessions: map[string]string{}, sent: map[string]string{},
	}

	s.Server = httptest.NewServer(s.routes())

	return s
}

// Toolbox is what a Server sells at first: the Toolbox's ZZP, Small team
// and Business by the month or the year, Gratis, and a licence paid once.
func Toolbox() []shop.Offer {
	pkg := func(code, name string, people int, month int64) shop.Offer {
		return shop.Offer{
			Product: code, Name: name, Names: map[string]string{"nl": name, "en": name, "it": name},
			Kind: shop.KindSubscription, Buyers: "business", Delivery: "toolbox", TrialDays: 30, People: people,
			Grants: []shop.Grant{{Tool: "flow", Limits: map[string]int{"people": people, "projects": shop.Unlimited}}},
			Prices: []shop.Price{
				{Term: shop.Month, Cents: month, VATPercent: 21, CentsWithVAT: withVAT(month)},
				{Term: shop.Year, Cents: month * 10, VATPercent: 21, CentsWithVAT: withVAT(month * 10)},
			},
		}
	}

	return []shop.Offer{
		pkg("toolbox-zzp", "Toolbox · ZZP", 1, 3900),
		pkg("toolbox-small", "Toolbox · Small team", 5, 14900),
		pkg("toolbox-business", "Toolbox · Business", 15, 34900),
		{
			Product: "toolbox-gratis", Name: "Toolbox · Gratis", Kind: shop.KindFree, Buyers: "business",
			Delivery: "toolbox", People: 1,
			Prices: []shop.Price{{Term: shop.Year, Cents: 0, VATPercent: 21, CentsWithVAT: 0}},
		},
		{
			Product: "licence", Name: "Licence", Kind: shop.KindOnce, Buyers: "everyone", Delivery: "manual",
			Prices: []shop.Price{{Term: shop.Once, Cents: 4900, VATPercent: 21, CentsWithVAT: withVAT(4900)}},
		},
	}
}

func withVAT(cents int64) int64 { return cents + (cents*21+50)/100 }

// BaseURL is the address of the API, for shop.WithBaseURL.
func (s *Server) BaseURL() string { return s.URL + "/api/v1" }

// Client is a client of the Server with its secret key.
func (s *Server) Client(options ...shop.Option) *shop.Client {
	c, err := shop.New(SecretKey, append([]shop.Option{shop.WithBaseURL(s.BaseURL())}, options...)...)
	if err != nil {
		panic(err)
	}

	return c
}

func (s *Server) id(prefix string) string {
	s.next++

	return fmt.Sprintf("%s_%d", prefix, s.next)
}

func token() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

// Code is the code of the last sign-in link mailed to email, or "".
func (s *Server) Code(email string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.sent[strings.ToLower(email)]
}

// Pay pays the order, as the provider would: the customer, the
// subscription or purchase, and an invoice. For Gratis it is the click on
// the link in Shop's mail, which begins it. It reports whether there was
// such an order not paid yet.
func (s *Server) Pay(orderID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	o, ok := s.orders[orderID]
	if !ok || o.state.Paid {
		return false
	}

	s.complete(o)

	return true
}

// complete turns o into what it buys; s.mu is held.
func (s *Server) complete(o *order) {
	now := s.Now().UTC()
	email := strings.ToLower(o.input.Email)

	c, ok := s.customers[email]
	if !ok {
		kind := shop.BuyerBusiness
		if o.input.Buyer == shop.BuyerPerson {
			kind = shop.BuyerPerson
		}

		company := o.input.Company
		if company == "" {
			company = o.input.ContactName
		}

		c = &customer{info: shop.Customer{
			Kind: kind, Company: company, ContactName: o.input.ContactName, Email: email, Country: o.input.Country,
		}}
		s.customers[email] = c
	}

	price, _ := o.offer.PriceFor(o.state.Term)
	o.state.Paid = true

	if o.offer.Kind == shop.KindOnce {
		p := &shop.Purchase{
			ID: s.id("pur"), Product: o.offer.Product, Name: o.offer.Name, TotalCents: price.CentsWithVAT,
			Status: shop.PurchasePaid, PaidAt: now,
		}
		c.purchases = append(c.purchases, p)
		o.state.Status = p.Status
	} else {
		end := now.AddDate(0, 1, 0)
		if o.state.Term == shop.Year {
			end = now.AddDate(1, 0, 0)
		}

		sub := &shop.Subscription{
			ID: s.id("sub"), Product: o.offer.Product, Name: o.offer.Name, Term: o.state.Term, Cents: price.Cents,
			VATPercent: price.VATPercent, Status: shop.StatusActive, Free: o.offer.Kind == shop.KindFree,
			PeriodStart: &now, PeriodEnd: &end, StartedAt: now,
		}

		if sub.Free {
			sub.Status = shop.StatusFree
		}

		c.subscriptions = append(c.subscriptions, sub)
		o.state.Status = sub.Status
	}

	if price.Cents > 0 {
		c.invoices = append(c.invoices, shop.Invoice{
			ID: s.id("inv"), Number: fmt.Sprintf("%d01%06d", now.Year(), s.next), Date: now,
			Cents: price.CentsWithVAT, What: o.offer.Name,
		})
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	api := "/api/v1"

	mux.HandleFunc("GET "+api+"/offers", s.key(false, s.offers))
	mux.HandleFunc("GET "+api+"/offers/{product}", s.key(false, s.offer))
	mux.HandleFunc("POST "+api+"/quotes", s.key(false, s.quote))
	mux.HandleFunc("POST "+api+"/orders", s.key(false, s.createOrder))
	mux.HandleFunc("GET "+api+"/orders/{id}", s.key(false, s.orderState))
	mux.HandleFunc("POST "+api+"/customers/link", s.key(false, s.link))
	mux.HandleFunc("POST "+api+"/customers/sessions", s.key(true, s.signIn))
	mux.HandleFunc("DELETE "+api+"/customers/sessions/current", s.key(true, s.signOut))
	mux.HandleFunc("GET "+api+"/me", s.key(true, s.me(s.getMe)))
	mux.HandleFunc("POST "+api+"/me/subscriptions/{id}/cancel", s.key(true, s.me(s.cancel(true))))
	mux.HandleFunc("POST "+api+"/me/subscriptions/{id}/resume", s.key(true, s.me(s.cancel(false))))
	mux.HandleFunc("GET "+api+"/me/subscriptions/{id}/change", s.key(true, s.me(s.changeOptions)))
	mux.HandleFunc("POST "+api+"/me/subscriptions/{id}/change", s.key(true, s.me(s.change)))
	mux.HandleFunc("POST "+api+"/me/subscriptions/{id}/change/cancel", s.key(true, s.me(s.changeCancel)))
	mux.HandleFunc("POST "+api+"/me/payment-method", s.key(true, s.me(s.paymentMethod)))
	mux.HandleFunc("GET "+api+"/me/invoices/{id}/pdf", s.key(true, s.me(s.invoicePDF)))

	// The provider's pages, for a browser in a test: paying, and coming
	// back.
	mux.HandleFunc("GET /pay/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.Pay(r.PathValue("id"))
		http.Redirect(w, r, s.Channel.Website+"/thanks?order="+r.PathValue("id"), http.StatusSeeOther)
	})

	return mux
}

// problem answers with an error of the API.
func problem(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	answer := map[string]any{"error": code, "message": message}
	if len(fields) > 0 {
		answer["fields"] = fields
	}

	writeJSON(w, status, answer)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// key lets a request in with a key of the channel, as Shop does; secret
// asks for the secret key.
func (s *Server) key(secret bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		origin := r.Header.Get("Origin")

		switch {
		case key != SecretKey && key != PublicKey:
			problem(w, http.StatusUnauthorized, shop.CodeBadKey, "The key is wrong, or revoked.", nil)
		case key == SecretKey && origin != "":
			problem(
				w,
				http.StatusForbidden,
				shop.CodeSecretInBrowser,
				"A secret key belongs on a server, never in a browser.",
				nil,
			)
		case key == PublicKey && !slices.Contains(s.Origins, origin):
			problem(w, http.StatusForbidden, shop.CodeOrigin, "This public key works only from the channel's sites.", nil)
		case secret && key != SecretKey:
			problem(w, http.StatusForbidden, shop.CodeSecretKey, "This needs the secret key, from a server.", nil)
		default:
			if key == PublicKey {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}

			s.mu.Lock()
			defer s.mu.Unlock()

			next(w, r)
		}
	}
}

// readJSON reads the body into v, or answers 400.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(v); err != nil {
		problem(w, http.StatusBadRequest, shop.CodeBadJSON, "This is no JSON Shop understands: "+err.Error(), nil)

		return false
	}

	return true
}

// lang is the language r asks for, as its first tag (da of da-DK); Dutch
// without one.
func lang(r *http.Request) string {
	l, _, _ := strings.Cut(r.Header.Get("Accept-Language"), ",")
	l, _, _ = strings.Cut(l, ";")
	l, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(l)), "-")

	if l == "" {
		return "nl"
	}

	return l
}

// named is o with its name in the language of r.
func named(o shop.Offer, r *http.Request) shop.Offer {
	if name := o.Names[lang(r)]; name != "" {
		o.Name = name
	}

	return o
}

func (s *Server) findOffer(product string) (shop.Offer, bool) {
	for _, o := range s.Offers {
		if o.Product == product {
			return o, true
		}
	}

	return shop.Offer{}, false
}
