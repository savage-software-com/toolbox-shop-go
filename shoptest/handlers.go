package shoptest

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	shop "github.com/savage-software-com/toolbox-shop-go"
)

func (s *Server) offers(w http.ResponseWriter, r *http.Request) {
	list := []shop.Offer{}
	for _, o := range s.Offers {
		list = append(list, named(o, r))
	}

	writeJSON(w, http.StatusOK, shop.Offers{Channel: s.Channel, Offers: list})
}

func (s *Server) offer(w http.ResponseWriter, r *http.Request) {
	o, ok := s.findOffer(r.PathValue("product"))
	if !ok {
		problem(w, http.StatusNotFound, shop.CodeNotFound, "Not found.", nil)

		return
	}

	writeJSON(w, http.StatusOK, named(o, r))
}

// eu are the countries of the EU besides the Netherlands.
var eu = []string{
	"AT", "BE", "BG", "CY", "CZ", "DE", "DK", "EE", "ES", "FI", "FR", "GR", "HR", "HU", "IE", "IT", "LT", "LU", "LV",
	"MT", "PL", "PT", "RO", "SE", "SI", "SK",
}

// price is what in costs: the quote, or what is wrong.
func (s *Server) price(in shop.OrderInput) (shop.Offer, shop.Quote, bool) {
	o, ok := s.findOffer(in.Product)
	if !ok {
		return o, shop.Quote{}, false
	}

	term := in.Term
	if o.Kind == shop.KindOnce {
		term = shop.Once
	}

	if o.Kind == shop.KindFree {
		term = shop.Year
	}

	q := shop.Quote{Product: o.Product, Term: term, VATPercent: 21, VATValid: in.VATNumber != ""}

	p, ok := o.PriceFor(term)
	if !ok {
		q.Problems = map[string]string{"term": "Choose a term the product has."}

		return o, q, true
	}

	q.Cents = p.Cents

	if in.DiscountCode != "" {
		percent, ok := s.Discounts[strings.ToUpper(in.DiscountCode)]
		if ok {
			q.DiscountCode = strings.ToUpper(in.DiscountCode)
			q.Discount = "-" + strconv.Itoa(percent) + " %"
			q.DiscountCents = q.Cents * int64(percent) / 100
		} else {
			q.Problems = map[string]string{"discount_code": "This code does not exist."}
		}
	}

	country := strings.ToUpper(in.Country)

	switch {
	case country == "NL" || country == "" || (in.Buyer == shop.BuyerPerson && slices.Contains(eu, country)):
		q.VATMode = shop.VATDutch
	case slices.Contains(eu, country) && in.VATNumber != "":
		q.VATMode, q.VATPercent = shop.VATReverse, 0
	default:
		q.VATMode, q.VATPercent = shop.VATOutside, 0
	}

	net := q.Cents - q.DiscountCents
	q.VATCents = (net*int64(q.VATPercent) + 50) / 100
	q.TotalCents = net + q.VATCents

	return o, q, true
}

func (s *Server) quote(w http.ResponseWriter, r *http.Request) {
	var in shop.OrderInput
	if !readJSON(w, r, &in) {
		return
	}

	_, q, ok := s.price(in)
	if !ok {
		problem(w, http.StatusNotFound, shop.CodeNotFound, "Not found.", nil)

		return
	}

	writeJSON(w, http.StatusOK, q)
}

// refuse says per field what is wrong with in.
func refuse(in shop.OrderInput, q shop.Quote) map[string]string {
	bad := map[string]string{}

	for field, message := range q.Problems {
		bad[field] = message
	}

	if !strings.Contains(in.Email, "@") {
		bad["email"] = "An e-mail address such as name@company.com."
	}

	if in.ContactName == "" {
		bad["contact_name"] = "Who is the contact?"
	}

	if in.Buyer != shop.BuyerPerson && in.Company == "" {
		bad["company"] = "The company's name."
	}

	if !in.AcceptTerms {
		bad["accept_terms"] = "Accept the terms."
	}

	return bad
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var in shop.OrderInput
	if !readJSON(w, r, &in) {
		return
	}

	o, q, ok := s.price(in)
	if !ok {
		problem(w, http.StatusNotFound, shop.CodeNotFound, "Not found.", nil)

		return
	}

	if bad := refuse(in, q); len(bad) > 0 {
		problem(w, http.StatusUnprocessableEntity, shop.CodeInvalid, "Not everything is right; see per field.", bad)

		return
	}

	if !s.Channel.Selling {
		problem(w, http.StatusConflict, shop.CodeNotSelling, "This channel takes no payments yet.", nil)

		return
	}

	id := s.id("ord")
	ord := &order{input: in, offer: o, created: s.Now().UTC(), state: shop.OrderState{
		Order: id, Product: o.Product, Name: named(o, r).Name, Kind: o.Kind, Term: q.Term, Toolbox: o.Delivery == "toolbox",
		CreatedAt: s.Now().UTC(),
	}}
	s.orders[id] = ord

	if o.Kind == shop.KindFree {
		// As at Shop, Gratis begins only after the click on the link in
		// its mail: Pay stands in for that click.
		writeJSON(w, http.StatusCreated, shop.OrderStarted{
			Order: id, Next: shop.NextCheckMail,
			URL: s.Channel.Website + "/thanks?order=" + id,
		})

		return
	}

	writeJSON(
		w,
		http.StatusCreated,
		shop.OrderStarted{Order: id, Next: shop.NextPay, Provider: "test", URL: s.URL + "/pay/" + id},
	)
}

func (s *Server) orderState(w http.ResponseWriter, r *http.Request) {
	o, ok := s.orders[r.PathValue("id")]
	if !ok {
		problem(w, http.StatusNotFound, shop.CodeNotFound, "Not found.", nil)

		return
	}

	writeJSON(w, http.StatusOK, o.state)
}

func (s *Server) link(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}

	if !readJSON(w, r, &in) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !strings.Contains(email, "@") {
		problem(w, http.StatusUnprocessableEntity, shop.CodeInvalid, "Not everything is right; see per field.",
			map[string]string{"email": "An e-mail address such as name@company.com."})

		return
	}

	if _, ok := s.customers[email]; ok {
		code := token()
		s.codes[code], s.sent[email] = email, code
	}

	writeJSON(w, http.StatusAccepted, map[string]bool{"sent": true})
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}

	if !readJSON(w, r, &in) {
		return
	}

	email, ok := s.codes[strings.TrimSpace(in.Code)]
	if !ok {
		problem(w, http.StatusUnauthorized, shop.CodeLink, "This link no longer works; ask for a new one.", nil)

		return
	}

	delete(s.codes, in.Code)

	session := token()
	s.sessions[session] = email

	writeJSON(w, http.StatusCreated, shop.Session{Session: session, ExpiresAt: s.Now().UTC().AddDate(0, 0, 7)})
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	delete(s.sessions, r.Header.Get("Shop-Customer"))
	w.WriteHeader(http.StatusNoContent)
}

// me lets a request in with the session of a customer.
func (s *Server) me(next func(http.ResponseWriter, *http.Request, *customer)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := s.customers[s.sessions[r.Header.Get("Shop-Customer")]]
		if !ok {
			problem(w, http.StatusUnauthorized, shop.CodeSession, "The customer is not (or no longer) signed in.", nil)

			return
		}

		next(w, r, c)
	}
}

func (s *Server) getMe(w http.ResponseWriter, _ *http.Request, c *customer) {
	me := shop.Me{
		Customer: c.info, Subscriptions: []shop.Subscription{}, Purchases: []shop.Purchase{},
		Invoices: append([]shop.Invoice{}, c.invoices...), ChangePaymentMethod: true,
	}

	for _, sub := range c.subscriptions {
		me.Subscriptions = append(me.Subscriptions, *sub)
	}

	for _, p := range c.purchases {
		me.Purchases = append(me.Purchases, *p)
	}

	writeJSON(w, http.StatusOK, me)
}

// subscription is c's subscription of the address, or a 404.
func subscription(w http.ResponseWriter, r *http.Request, c *customer) (*shop.Subscription, bool) {
	for _, sub := range c.subscriptions {
		if sub.ID == r.PathValue("id") {
			return sub, true
		}
	}

	problem(w, http.StatusNotFound, shop.CodeNotFound, "Not found.", nil)

	return nil, false
}

func (s *Server) cancel(cancel bool) func(http.ResponseWriter, *http.Request, *customer) {
	return func(w http.ResponseWriter, r *http.Request, c *customer) {
		sub, ok := subscription(w, r, c)
		if !ok {
			return
		}

		if sub.Status == shop.StatusEnded {
			problem(w, http.StatusConflict, shop.CodeCannotChange, "This subscription cannot be changed now.", nil)

			return
		}

		sub.CancelAtPeriodEnd, sub.Status = cancel, shop.StatusActive
		if cancel {
			sub.Status = shop.StatusCanceling
		}

		writeJSON(w, http.StatusOK, sub)
	}
}

// plan is what changing sub to product and term does, or false when it
// cannot.
func (s *Server) plan(sub *shop.Subscription, product string, term shop.Term) (shop.ChangePlan, bool) {
	o, ok := s.findOffer(product)
	if !ok || o.Kind != shop.KindSubscription || (product == sub.Product && term == sub.Term) {
		return shop.ChangePlan{}, false
	}

	price, ok := o.PriceFor(term)
	if !ok {
		return shop.ChangePlan{}, false
	}

	p := shop.ChangePlan{Product: o.Product, Name: o.Name, Term: term, Cents: price.Cents, Fits: true}
	p.Now = term == sub.Term && price.Cents > sub.Cents

	if p.Now {
		p.DiffCents = price.Cents - sub.Cents
	} else {
		p.At = sub.PeriodEnd
	}

	if misfits := s.DoesNotFit[product]; len(misfits) > 0 && !p.Now {
		p.Fits, p.Misfits = false, misfits
	}

	return p, true
}

func (s *Server) changeOptions(w http.ResponseWriter, r *http.Request, c *customer) {
	sub, ok := subscription(w, r, c)
	if !ok {
		return
	}

	answer := shop.ChangeOptions{Subscription: *sub, Options: []shop.Offer{}}

	for _, o := range s.Offers {
		if o.Kind == shop.KindSubscription && o.Product != sub.Product {
			answer.Options = append(answer.Options, named(o, r))
		}
	}

	if product := r.URL.Query().Get("product"); product != "" {
		p, ok := s.plan(sub, product, shop.Term(r.URL.Query().Get("term")))
		if !ok {
			problem(
				w,
				http.StatusUnprocessableEntity,
				shop.CodeNoChange,
				"That is not possible: choose another package or term.",
				nil,
			)

			return
		}

		answer.Plan = &p
	}

	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) change(w http.ResponseWriter, r *http.Request, c *customer) {
	sub, ok := subscription(w, r, c)
	if !ok {
		return
	}

	var in shop.ChangeInput
	if !readJSON(w, r, &in) {
		return
	}

	p, ok := s.plan(sub, in.Product, in.Term)

	switch {
	case !ok:
		problem(
			w,
			http.StatusUnprocessableEntity,
			shop.CodeNoChange,
			"That is not possible: choose another package or term.",
			nil,
		)
	case !p.Fits:
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": shop.CodeDoesNotFit, "message": "Your team does not fit this package yet.", "misfits": p.Misfits,
		})
	case p.Now:
		sub.Product, sub.Name, sub.Cents = p.Product, p.Name, p.Cents
		writeJSON(w, http.StatusOK, p)
	default:
		sub.Pending = &shop.PendingChange{Product: p.Product, Name: p.Name, Term: p.Term, Cents: p.Cents, At: *p.At}
		writeJSON(w, http.StatusOK, p)
	}
}

func (s *Server) changeCancel(w http.ResponseWriter, r *http.Request, c *customer) {
	sub, ok := subscription(w, r, c)
	if !ok {
		return
	}

	sub.Pending = nil
	writeJSON(w, http.StatusOK, sub)
}

func (s *Server) paymentMethod(w http.ResponseWriter, _ *http.Request, _ *customer) {
	writeJSON(w, http.StatusOK, map[string]string{"url": s.URL + "/portal"})
}

func (s *Server) invoicePDF(w http.ResponseWriter, r *http.Request, c *customer) {
	for _, i := range c.invoices {
		if i.ID == r.PathValue("id") {
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `attachment; filename="`+i.Number+`.pdf"`)
			_, _ = w.Write([]byte("%PDF-1.4\n% invoice " + i.Number + "\n"))

			return
		}
	}

	problem(w, http.StatusNotFound, shop.CodeNotFound, "Not found.", nil)
}
