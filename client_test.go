package shop_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	shop "github.com/savage-software-com/toolbox-shop-go"
	"github.com/savage-software-com/toolbox-shop-go/shoptest"
)

// client is a client of srv with its secret key, whose answers are checked
// against the contract.
func client(t *testing.T, srv *shoptest.Server) *shop.Client {
	t.Helper()

	c, err := shop.New(shoptest.SecretKey, shop.WithBaseURL(srv.BaseURL()), shop.WithHTTPClient(checked(t, srv.BaseURL())),
		shop.WithUserAgent("test-store/1"))
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func order() shop.OrderInput {
	return shop.OrderInput{
		Product: "toolbox-small", Term: shop.Year, Company: "Bakkerij Mol", Registration: "12345678",
		VATNumber: "NL004433008B71", Street: "Dorpsstraat 1", Postcode: "1234 AB", City: "Utrecht", Country: "NL",
		ContactName: "Lars Mol", Email: "lars@bakkerij.test", AcceptTerms: true,
	}
}

func TestNewRefusesWhatIsNoKey(t *testing.T) {
	for _, key := range []string{"", "stripe_key_123", "shop_xx_1"} {
		if _, err := shop.New(key); err == nil {
			t.Errorf("New(%q) took it", key)
		}
	}
}

// A storefront sells: the offers in a language, a quote, an order that is
// refused and one that goes, and its state before and after the payment.
func TestOffersQuoteAndOrder(t *testing.T) {
	srv := shoptest.New()
	defer srv.Close()

	srv.Offers[1].Names["it"] = "Toolbox · Piccolo team"

	c := client(t, srv)
	ctx := shop.WithLanguage(t.Context(), "it")

	offers, err := c.Offers(ctx)
	if err != nil || offers.Channel.Slug != "savage-software-com" || len(offers.Offers) != 5 ||
		offers.Offers[1].Name != "Toolbox · Piccolo team" {
		t.Fatalf("offers %+v, %v", offers, err)
	}

	if p, ok := offers.Offers[1].PriceFor(shop.Year); !ok || p.Cents != 149000 || p.CentsWithVAT != 180290 {
		t.Fatalf("the price of a year: %+v", p)
	}

	// A team with Danish customers: any language of the team, such as da.
	srv.Offers[1].Names["da"] = "Toolbox · Lille team"

	if o, err := c.Offer(
		shop.WithLanguage(t.Context(), "da-DK"),
		"toolbox-small",
	); err != nil ||
		o.Name != "Toolbox · Lille team" {
		t.Fatalf("in Danish: %+v, %v", o, err)
	}

	if _, err := c.Offer(t.Context(), "nothing"); !shop.IsCode(err, shop.CodeNotFound) {
		t.Fatalf("an unknown product: %v", err)
	}

	in := order()
	in.DiscountCode = "welcome10"

	q, err := c.Quote(t.Context(), in)
	if err != nil || q.DiscountCode != "WELCOME10" || q.DiscountCents != 14900 || q.VATMode != shop.VATDutch ||
		q.TotalCents != 162261 {
		t.Fatalf("quote %+v, %v", q, err)
	}

	in.Country, in.VATNumber, in.DiscountCode = "IT", "IT12345678901", "NOPE"

	q, err = c.Quote(t.Context(), in)
	if err != nil || q.VATMode != shop.VATReverse || q.VATCents != 0 || q.Problems["discount_code"] == "" {
		t.Fatalf("a quote for Italy with a wrong code %+v, %v", q, err)
	}

	bad := order()
	bad.AcceptTerms, bad.Email = false, "nobody"

	_, err = c.CreateOrder(t.Context(), bad)

	var e *shop.Error
	if !errors.As(err, &e) || e.StatusCode != http.StatusUnprocessableEntity || e.Code != shop.CodeInvalid ||
		e.Fields["accept_terms"] == "" || e.Fields["email"] == "" {
		t.Fatalf("a bad order: %v", err)
	}

	started, err := c.CreateOrder(t.Context(), order())
	if err != nil || started.Next != shop.NextPay || !strings.HasPrefix(started.URL, srv.URL+"/pay/") {
		t.Fatalf("an order %+v, %v", started, err)
	}

	state, err := c.Order(t.Context(), started.Order)
	if err != nil || state.Paid || state.Status != "" || state.Term != shop.Year || !state.Toolbox {
		t.Fatalf("before the payment %+v, %v", state, err)
	}

	if !srv.Pay(started.Order) || srv.Pay(started.Order) {
		t.Fatal("paid not once")
	}

	if state, _ = c.Order(t.Context(), started.Order); !state.Paid || state.Status != shop.StatusActive {
		t.Fatalf("after the payment %+v", state)
	}

	gratis := order()
	gratis.Product, gratis.Term, gratis.Email = "toolbox-gratis", "", "free@bakkerij.test"

	if started, err = c.CreateOrder(t.Context(), gratis); err != nil || started.Next != shop.NextCheckMail {
		t.Fatalf("Gratis %+v, %v", started, err)
	}

	if state, _ = c.Order(t.Context(), started.Order); state.Paid {
		t.Fatalf("Gratis before the click in the mail %+v", state)
	}

	if !srv.Pay(started.Order) {
		t.Fatal("the click in the mail")
	}

	if state, _ = c.Order(t.Context(), started.Order); !state.Paid || state.Status != shop.StatusFree {
		t.Fatalf("Gratis after the click in the mail %+v", state)
	}

	srv.Channel.Selling = false

	if _, err := c.CreateOrder(t.Context(), order()); !shop.IsCode(err, shop.CodeNotSelling) {
		t.Fatalf("a channel that does not sell: %v", err)
	}
}

// The customer's part: a link, a session, and what the customer's page
// does, up to signing out.
func TestTheCustomersPart(t *testing.T) {
	srv := shoptest.New()
	defer srv.Close()

	srv.DoesNotFit = map[string][]string{"toolbox-zzp": {"5 people in your team, this package is for 1"}}

	c := client(t, srv)
	ctx := t.Context()

	started, _ := c.CreateOrder(ctx, order())
	srv.Pay(started.Order)

	if err := c.RequestSignInLink(ctx, "nobody@nowhere.test"); err != nil || srv.Code("nobody@nowhere.test") != "" {
		t.Fatalf("a link to nobody: %v", err)
	}

	if err := c.RequestSignInLink(ctx, "Lars@Bakkerij.test"); err != nil {
		t.Fatal(err)
	}

	if _, err := c.SignIn(ctx, "wrong"); !shop.IsCode(err, shop.CodeLink) {
		t.Fatalf("a wrong code: %v", err)
	}

	session, err := c.SignIn(ctx, srv.Code("lars@bakkerij.test"))
	if err != nil || session.Session == "" || session.ExpiresAt.Before(time.Now().AddDate(0, 0, 6)) {
		t.Fatalf("session %+v, %v", session, err)
	}

	me, err := c.Me(ctx, session.Session)
	if err != nil || me.Customer.Company != "Bakkerij Mol" || len(me.Subscriptions) != 1 || len(me.Invoices) != 1 {
		t.Fatalf("me %+v, %v", me, err)
	}

	id := me.Subscriptions[0].ID

	if sub, err := c.CancelSubscription(ctx, session.Session, id); err != nil || !sub.CancelAtPeriodEnd ||
		sub.Status != shop.StatusCanceling {
		t.Fatalf("cancel %+v, %v", sub, err)
	}

	if sub, err := c.ResumeSubscription(ctx, session.Session, id); err != nil || sub.CancelAtPeriodEnd {
		t.Fatalf("resume %+v, %v", sub, err)
	}

	options, err := c.ChangeOptions(ctx, session.Session, id, &shop.ChangeInput{Product: "toolbox-business", Term: shop.Year})
	if err != nil || len(options.Options) != 2 || options.Plan == nil || !options.Plan.Now || options.Plan.DiffCents != 200000 {
		t.Fatalf("options %+v, %v", options, err)
	}

	if _, err := c.ChangeSubscription(
		ctx,
		session.Session,
		id,
		shop.ChangeInput{Product: "toolbox-small", Term: shop.Year},
	); !shop.IsCode(
		err,
		shop.CodeNoChange,
	) {
		t.Fatalf("a change to the same: %v", err)
	}

	_, err = c.ChangeSubscription(ctx, session.Session, id, shop.ChangeInput{Product: "toolbox-zzp", Term: shop.Year})

	var e *shop.Error
	if !errors.As(err, &e) || e.Code != shop.CodeDoesNotFit || len(e.Misfits) != 1 {
		t.Fatalf("a team that does not fit: %v", err)
	}

	srv.DoesNotFit = nil

	plan, err := c.ChangeSubscription(ctx, session.Session, id, shop.ChangeInput{Product: "toolbox-zzp", Term: shop.Year})
	if err != nil || plan.Now || plan.At == nil {
		t.Fatalf("smaller at the end %+v, %v", plan, err)
	}

	if sub, err := c.CancelChange(ctx, session.Session, id); err != nil || sub.Pending != nil {
		t.Fatalf("let the change go %+v, %v", sub, err)
	}

	if address, err := c.PaymentMethodURL(ctx, session.Session); err != nil || !strings.HasPrefix(address, srv.URL) {
		t.Fatalf("payment method %q, %v", address, err)
	}

	pdf, name, err := c.InvoicePDF(ctx, session.Session, me.Invoices[0].ID)
	if err != nil || !strings.HasPrefix(string(pdf), "%PDF") || name != me.Invoices[0].Number+".pdf" {
		t.Fatalf("invoice %q %q, %v", pdf, name, err)
	}

	if err := c.SignOut(ctx, session.Session); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Me(ctx, session.Session); !shop.IsCode(err, shop.CodeSession) {
		t.Fatalf("after signing out: %v", err)
	}
}

// A public key is for a browser: from a server it is refused, and the
// client does not even try the customer's part with it.
func TestAPublicKey(t *testing.T) {
	srv := shoptest.New()
	defer srv.Close()

	c, err := shop.New(shoptest.PublicKey, shop.WithBaseURL(srv.BaseURL()), shop.WithHTTPClient(checked(t, srv.BaseURL())))
	if err != nil || c.Secret() {
		t.Fatal(err)
	}

	if _, err := c.Offers(t.Context()); !shop.IsCode(err, shop.CodeOrigin) {
		t.Fatalf("a public key from a server: %v", err)
	}

	if _, err := c.Me(t.Context(), "x"); !errors.Is(err, shop.ErrSecretKey) {
		t.Fatalf("the customer's part with a public key: %v", err)
	}
}

// An answer that is no JSON of the API still becomes an Error, with the
// wait of Retry-After.
func TestErrorsThatAreNotJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "slow down", http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c, _ := shop.New(shoptest.SecretKey, shop.WithBaseURL(srv.URL))

	_, err := c.Offers(t.Context())

	var e *shop.Error
	if !errors.As(err, &e) || e.StatusCode != http.StatusTooManyRequests || e.RetryAfter != time.Minute ||
		e.Message != "slow down" {
		t.Fatalf("not JSON: %#v", err)
	}
}

// The session's cookie: HttpOnly, Secure, SameSite Lax, until the session
// ends; and gone again.
func TestCookies(t *testing.T) {
	cookies := shop.Cookies{}
	w := httptest.NewRecorder()
	cookies.Set(w, &shop.Session{Session: "abc", ExpiresAt: time.Now().Add(time.Hour)})

	set := w.Result().Cookies()
	if len(set) != 1 || set[0].Name != "shop_customer" || set[0].Value != "abc" || !set[0].HttpOnly || !set[0].Secure ||
		set[0].SameSite != http.SameSiteLaxMode || set[0].MaxAge < 3500 {
		t.Fatalf("cookie %+v", set)
	}

	r := httptest.NewRequest(http.MethodGet, "/account", nil)
	r.AddCookie(set[0])

	if cookies.Get(r) != "abc" {
		t.Fatal("no session from the cookie")
	}

	w = httptest.NewRecorder()
	cookies.Clear(w)

	if gone := w.Result().Cookies(); len(gone) != 1 || gone[0].MaxAge >= 0 {
		t.Fatalf("cleared %+v", gone)
	}
}
