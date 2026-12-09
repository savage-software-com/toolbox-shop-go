package shop

import "time"

// The types follow the contract of the storefront API, openapi.json, field
// for field; amounts are in euro cents, times in UTC.

// Term is how a product is paid: by the month, by the year, or once.
type Term string

// The terms.
const (
	Month Term = "month"
	Year  Term = "year"
	Once  Term = "once"
)

// Kind is how a product is sold.
type Kind string

// The kinds.
const (
	KindSubscription Kind = "subscription"
	KindOnce         Kind = "once"
	KindFree         Kind = "free"
)

// Channel is the channel a key is of.
type Channel struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Website  string `json:"website,omitempty"`
	TermsURL string `json:"terms_url,omitempty"`
	// Selling is false while the channel takes no payments yet.
	Selling bool `json:"selling"`
}

// Price is what a term costs: without VAT, the Dutch VAT a business in the
// Netherlands or a private person in the EU pays on top, and with it.
type Price struct {
	Term         Term  `json:"term"`
	Cents        int64 `json:"cents"`
	VATPercent   int   `json:"vat_percent"`
	CentsWithVAT int64 `json:"cents_with_vat"`
}

// Grant is what a Toolbox package gives in one tool: per limit (people,
// projects, …) how many, -1 for no limit.
type Grant struct {
	Tool   string         `json:"tool"`
	Limits map[string]int `json:"limits"`
}

// Unlimited is the value of a limit without an end.
const Unlimited = -1

// Category is a category of Catalog on offer as a whole.
type Category struct {
	ID string `json:"id"`
	// Path is the category with its parents, such as "Software › Navigation".
	Path string `json:"path"`
}

// Offer is what a channel sells: a product with its prices, or every
// product of a category (Category set; prices are then per product).
type Offer struct {
	Product  string            `json:"product,omitempty"`
	Category *Category         `json:"category,omitempty"`
	Name     string            `json:"name"`
	Names    map[string]string `json:"names,omitempty"`
	Kind     Kind              `json:"kind"`
	// Buyers is business, or everyone (private persons too).
	Buyers string `json:"buyers"`
	// Delivery is toolbox (access in Account) or manual (the team delivers).
	Delivery  string  `json:"delivery"`
	TrialDays int     `json:"trial_days,omitempty"`
	TrialCard bool    `json:"trial_card,omitempty"`
	People    int     `json:"people,omitempty"`
	Grants    []Grant `json:"grants,omitempty"`
	Prices    []Price `json:"prices,omitempty"`
}

// PriceFor is the price of term, and whether the offer has one.
func (o Offer) PriceFor(term Term) (Price, bool) {
	for _, p := range o.Prices {
		if p.Term == term {
			return p, true
		}
	}

	return Price{}, false
}

// Offers is the channel and what it sells.
type Offers struct {
	Channel Channel `json:"channel"`
	Offers  []Offer `json:"offers"`
}

// Buyer kinds of an order.
const (
	BuyerBusiness = "business"
	BuyerPerson   = "person"
)

// OrderInput is an order, or the question what one costs (Quote).
type OrderInput struct {
	Product string `json:"product"`
	// Term is month or year for a subscription, empty for a purchase paid
	// once.
	Term         Term   `json:"term,omitempty"`
	DiscountCode string `json:"discount_code,omitempty"`
	// Buyer is BuyerBusiness (the default) or BuyerPerson.
	Buyer        string `json:"buyer,omitempty"`
	Company      string `json:"company,omitempty"`
	Registration string `json:"registration,omitempty"`
	VATNumber    string `json:"vat_number,omitempty"`
	Street       string `json:"street,omitempty"`
	Postcode     string `json:"postcode,omitempty"`
	City         string `json:"city,omitempty"`
	// Country is ISO 3166-1 alpha-2, such as NL or IT.
	Country     string `json:"country,omitempty"`
	ContactName string `json:"contact_name,omitempty"`
	Email       string `json:"email,omitempty"`
	AcceptTerms bool   `json:"accept_terms,omitempty"`
	// Waiver is a private person waiving the right of withdrawal for a
	// delivery that starts at once.
	Waiver bool `json:"waiver,omitempty"`
	// Trial starts with the offer's trial, when it has one.
	Trial bool `json:"trial,omitempty"`
	// AfterFree has the payment start when the customer's year of Gratis
	// ends.
	AfterFree bool `json:"after_free,omitempty"`
}

// VAT modes of a quote.
const (
	VATDutch   = "nl"
	VATReverse = "reverse"
	VATOutside = "outside"
)

// Quote is what an order would cost this buyer now.
type Quote struct {
	Product       string `json:"product"`
	Term          Term   `json:"term"`
	Cents         int64  `json:"cents"`
	DiscountCode  string `json:"discount_code,omitempty"`
	Discount      string `json:"discount,omitempty"`
	DiscountCents int64  `json:"discount_cents"`
	// VATMode is VATDutch, VATReverse or VATOutside.
	VATMode    string `json:"vat_mode,omitempty"`
	VATPercent int    `json:"vat_percent"`
	VATValid   bool   `json:"vat_valid"`
	VATCents   int64  `json:"vat_cents"`
	TotalCents int64  `json:"total_cents"`
	// Problems says per field what does not hold yet: the order would be
	// refused.
	Problems map[string]string `json:"problems,omitempty"`
}

// What comes after an order is begun.
const (
	// NextPay sends the customer to the provider's payment page.
	NextPay = "pay"
	// NextDone has nothing to pay: on to the thank-you page.
	NextDone = "done"
	// NextCheckMail is Gratis, which begins only after the customer clicks
	// the link Shop mailed: on to the thank-you page, which says so.
	NextCheckMail = "check_mail"
)

// OrderStarted is an order begun: send the customer to URL.
type OrderStarted struct {
	Order    string `json:"order"`
	Next     string `json:"next"`
	Provider string `json:"provider,omitempty"`
	URL      string `json:"url"`
}

// OrderState is how an order stands, for a thank-you page.
type OrderState struct {
	Order   string `json:"order"`
	Product string `json:"product"`
	Name    string `json:"name"`
	Kind    Kind   `json:"kind"`
	Term    Term   `json:"term"`
	// Status is the status of the subscription or purchase it led to; empty
	// while the payment is on its way.
	Status string `json:"status"`
	// Paid says it went through: paid, or begun (Gratis, a trial).
	Paid bool `json:"paid"`
	// Toolbox says it gives access in Account.
	Toolbox   bool      `json:"toolbox"`
	CreatedAt time.Time `json:"created_at"`
}

// Session is a signed-in customer's session. Keep it on the server, or in a
// cookie scripts cannot read (see Cookies).
type Session struct {
	Session   string    `json:"session"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Customer is who is signed in.
type Customer struct {
	// Kind is business or person.
	Kind        string `json:"kind"`
	Company     string `json:"company"`
	ContactName string `json:"contact_name"`
	Email       string `json:"email"`
	Country     string `json:"country"`
}

// Statuses of a subscription.
const (
	StatusPending   = "pending"
	StatusTrial     = "trial"
	StatusFree      = "free"
	StatusActive    = "active"
	StatusPastDue   = "past_due"
	StatusCanceling = "canceling"
	StatusEnded     = "ended"
)

// PendingChange is a change planned for the end of the period.
type PendingChange struct {
	Product string    `json:"product"`
	Name    string    `json:"name"`
	Term    Term      `json:"term"`
	Cents   int64     `json:"cents"`
	At      time.Time `json:"at"`
}

// Subscription is a subscription as its customer sees it.
type Subscription struct {
	ID         string `json:"id"`
	Product    string `json:"product"`
	Name       string `json:"name"`
	Term       Term   `json:"term"`
	Cents      int64  `json:"cents"`
	VATPercent int    `json:"vat_percent"`
	Status     string `json:"status"`
	// Free is a year of Gratis, without a payment.
	Free        bool       `json:"free"`
	PeriodStart *time.Time `json:"period_start,omitempty"`
	// PeriodEnd is the end of the period paid for, exclusive.
	PeriodEnd         *time.Time     `json:"period_end,omitempty"`
	CancelAtPeriodEnd bool           `json:"cancel_at_period_end"`
	DiscountCode      string         `json:"discount_code,omitempty"`
	StartedAt         time.Time      `json:"started_at"`
	EndedAt           *time.Time     `json:"ended_at,omitempty"`
	Pending           *PendingChange `json:"pending,omitempty"`
}

// Statuses of a purchase paid once.
const (
	PurchasePaid      = "paid"
	PurchaseDelivered = "delivered"
)

// Purchase is a purchase paid once.
type Purchase struct {
	ID          string     `json:"id"`
	Product     string     `json:"product"`
	Name        string     `json:"name"`
	TotalCents  int64      `json:"total_cents"`
	Status      string     `json:"status"`
	PaidAt      time.Time  `json:"paid_at"`
	DeliveredAt *time.Time `json:"delivered_at,omitempty"`
	// DeliveryNote is what the team wrote when it delivered, such as a
	// licence code.
	DeliveryNote string `json:"delivery_note,omitempty"`
}

// Invoice is an invoice or credit note of the customer.
type Invoice struct {
	ID     string    `json:"id"`
	Number string    `json:"number"`
	Date   time.Time `json:"date"`
	Cents  int64     `json:"cents"`
	What   string    `json:"what"`
	Credit bool      `json:"credit"`
}

// Me is what the signed-in customer has at the channel's team.
type Me struct {
	Customer      Customer       `json:"customer"`
	Subscriptions []Subscription `json:"subscriptions"`
	Purchases     []Purchase     `json:"purchases"`
	Invoices      []Invoice      `json:"invoices"`
	// ChangePaymentMethod says the customer can change how they pay
	// (PaymentMethodURL).
	ChangePaymentMethod bool `json:"change_payment_method"`
}

// ChangeInput is a change of a subscription to another product or term.
type ChangeInput struct {
	Product string `json:"product"`
	Term    Term   `json:"term"`
}

// ChangePlan is what a change does: at once (Now, with DiffCents paid now)
// or at the end of the period (At).
type ChangePlan struct {
	Product       string     `json:"product"`
	Name          string     `json:"name"`
	Term          Term       `json:"term"`
	Now           bool       `json:"now"`
	At            *time.Time `json:"at,omitempty"`
	Cents         int64      `json:"cents"`
	DiffCents     int64      `json:"diff_cents"`
	DiscountCode  string     `json:"discount_code,omitempty"`
	KeepsDiscount bool       `json:"keeps_discount"`
	// Fits is false when the team uses more than the package allows;
	// Misfits say what.
	Fits    bool     `json:"fits"`
	Misfits []string `json:"misfits,omitempty"`
}

// ChangeOptions are the products a subscription can change to, and with a
// preview what that change does.
type ChangeOptions struct {
	Subscription Subscription `json:"subscription"`
	Options      []Offer      `json:"options"`
	Plan         *ChangePlan  `json:"plan,omitempty"`
}
