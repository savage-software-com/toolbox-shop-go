//go:build integration

package shop_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	shop "github.com/savage-software-com/toolbox-shop-go"
)

// TestAgainstShop runs the client against a real Shop: shop-dev, Shop's
// program for one machine, with its stand-in payment page and its tools
// under /dev (go test -tags integration, or task test:shop; SHOP_DEV_URL is
// http://127.0.0.1:7901 when not set). Every answer is checked against
// openapi.json, and the copy of the contract must be Shop's own.
func TestAgainstShop(t *testing.T) {
	base := os.Getenv("SHOP_DEV_URL")
	if base == "" {
		base = "http://127.0.0.1:7901"
	}

	sameContract(t)

	dev := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	var key struct {
		Key string `json:"key"`
	}

	devCall(t, dev, http.MethodPost, base+"/dev/keys?channel=savage-software-com&kind=secret", &key)

	c, err := shop.New(key.Key, shop.WithBaseURL(base+"/api/v1"), shop.WithHTTPClient(checked(t, base+"/api/v1")))
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()

	offers, err := c.Offers(shop.WithLanguage(ctx, "en"))
	if err != nil || len(offers.Offers) == 0 {
		t.Fatalf("offers %+v, %v", offers, err)
	}

	email := fmt.Sprintf("go-client-%d@example.test", time.Now().UnixNano())
	in := order()
	in.Email = email

	if q, err := c.Quote(ctx, in); err != nil || q.TotalCents != 180290 || q.VATMode != shop.VATDutch {
		t.Fatalf("quote %+v, %v", q, err)
	}

	if _, err := c.CreateOrder(
		ctx,
		shop.OrderInput{Product: "toolbox-small", Term: shop.Year},
	); !shop.IsCode(
		err,
		shop.CodeInvalid,
	) {
		t.Fatalf("an empty order: %v", err)
	}

	started, err := c.CreateOrder(ctx, in)
	if err != nil || started.Next != shop.NextPay {
		t.Fatalf("order %+v, %v", started, err)
	}

	// Paying at shop-dev's stand-in of the payment page.
	devCall(t, dev, http.MethodPost, started.URL, nil)

	state := waitPaid(t, c, started.Order)
	if state.Status != shop.StatusActive || !state.Toolbox {
		t.Fatalf("paid %+v", state)
	}

	session := signIn(t, c, dev, base, email)

	me, err := c.Me(ctx, session)
	if err != nil || me.Customer.Email != email || len(me.Subscriptions) != 1 {
		t.Fatalf("me %+v, %v", me, err)
	}

	id := me.Subscriptions[0].ID

	if sub, err := c.CancelSubscription(ctx, session, id); err != nil || !sub.CancelAtPeriodEnd {
		t.Fatalf("cancel %+v, %v", sub, err)
	}

	if sub, err := c.ResumeSubscription(ctx, session, id); err != nil || sub.CancelAtPeriodEnd {
		t.Fatalf("resume %+v, %v", sub, err)
	}

	options, err := c.ChangeOptions(ctx, session, id, &shop.ChangeInput{Product: "toolbox-business", Term: shop.Year})
	if err != nil || options.Plan == nil || !options.Plan.Now {
		t.Fatalf("change options %+v, %v", options, err)
	}

	if address, err := c.PaymentMethodURL(ctx, session); err != nil || address == "" {
		t.Fatalf("payment method %q, %v", address, err)
	}

	for _, invoice := range me.Invoices {
		if pdf, _, err := c.InvoicePDF(ctx, session, invoice.ID); err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
			t.Fatalf("invoice %s: %v", invoice.Number, err)
		}
	}

	if err := c.SignOut(ctx, session); err != nil {
		t.Fatal(err)
	}
}

// sameContract fails when the copy of the contract differs from the one in
// a checkout of Shop beside this one.
func sameContract(t *testing.T) {
	t.Helper()

	theirs, err := os.ReadFile("../shop/api/openapi.json")
	if err != nil {
		t.Log("no checkout of Shop beside this one: the copy of openapi.json is not compared")

		return
	}

	ours, _ := os.ReadFile("openapi.json")
	if !bytes.Equal(ours, theirs) {
		t.Fatal("openapi.json differs from Shop's api/openapi.json: copy it, and follow the change")
	}
}

func devCall(t *testing.T, dev *http.Client, method, address string, out any) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, address, nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := dev.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v (is shop-dev running? task dev in the Shop repository)", method, address, err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= http.StatusBadRequest {
		t.Fatalf("%s %s: %s", method, address, resp.Status)
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: %v", method, address, err)
		}
	}
}

func waitPaid(t *testing.T, c *shop.Client, id string) *shop.OrderState {
	t.Helper()

	for range 40 {
		state, err := c.Order(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}

		if state.Paid {
			return state
		}

		time.Sleep(250 * time.Millisecond)
	}

	t.Fatal("the order was not paid within ten seconds")

	return nil
}

// signIn asks for a link to email, reads it from shop-dev's mail, and
// signs in with its code.
func signIn(t *testing.T, c *shop.Client, dev *http.Client, base, email string) string {
	t.Helper()

	var before []struct{}

	devCall(t, dev, http.MethodGet, base+"/dev/mails", &before)

	if err := c.RequestSignInLink(t.Context(), email); err != nil {
		t.Fatal(err)
	}

	var mails []struct {
		To   []string `json:"to"`
		Text string   `json:"text"`
	}

	devCall(t, dev, http.MethodGet, fmt.Sprintf("%s/dev/mails?from=%d", base, len(before)), &mails)

	code := regexp.MustCompile(`[?&](?:code|t)=([^\s&]+)`)

	for _, m := range mails {
		if len(m.To) == 1 && strings.EqualFold(m.To[0], email) {
			if found := code.FindStringSubmatch(m.Text); found != nil {
				value, _ := url.QueryUnescape(found[1])

				session, err := c.SignIn(t.Context(), value)
				if err != nil {
					t.Fatal(err)
				}

				return session.Session
			}
		}
	}

	t.Fatalf("no sign-in link to %s in shop-dev's mail", email)

	return ""
}
