# toolbox-shop-go

The Go client of the **storefront API of Shop**, the sales tool of the
Savage Software Toolbox. With it a storefront's server shows what a channel
sells, asks what an order costs a buyer, begins an order and sends the
customer to the payment page. It also gives the customer their own page:
sign in by mail, cancel or change a subscription, and download invoices.

```sh
go get github.com/savage-software-com/toolbox-shop-go
```

There is no other dependency than Go's standard library, from Go 1.24.
Clients for PHP and JavaScript follow the same contract (`openapi.json`):
toolbox-shop-php and toolbox-shop-js.

## Keys

A team makes the keys of a channel in Shop (Channels › the channel › Keys
for the storefront API). Shop shows a key once.

| Key | Begins with | Where | May |
| --- | --- | --- | --- |
| secret | `shop_sk_` | on a server, never in a browser | everything |
| public | `shop_pk_` | in a browser, only from the channel's own sites | the offers, a quote, beginning an order, its state, a sign-in link |

This client runs on a server, so give it the **secret key**, from the
environment, never from code. Shop refuses a secret key that comes from a
browser; revoke such a key at once.

## Selling

```go
client, err := shop.New(os.Getenv("SHOP_SECRET_KEY"))

// What the channel sells, with names in the visitor's language when the team has it
// (any language chosen at Account, such as da); Shop's messages in nl, en or it.
offers, err := client.Offers(shop.WithLanguage(ctx, "it"))
for _, o := range offers.Offers {
	if p, ok := o.PriceFor(shop.Year); ok {
		fmt.Println(o.Name, p.Cents, p.CentsWithVAT) // euro cents
	}
}

order := shop.OrderInput{
	Product: "toolbox-small", Term: shop.Year,
	Company: "Bakkerij Mol", Registration: "12345678", VATNumber: "NL004433008B71",
	Street: "Dorpsstraat 1", Postcode: "1234 AB", City: "Utrecht", Country: "NL",
	ContactName: "Lars Mol", Email: "lars@bakkerij.example", AcceptTerms: true,
}

// What it costs this buyer: a discount code, and VAT after checking the
// VAT number at VIES. Problems lists what would make the order fail.
quote, err := client.Quote(ctx, order)

// Begin the order, and send the customer to the payment page. Shop never
// takes card details at the storefront.
started, err := client.CreateOrder(ctx, order)
var refused *shop.Error
if errors.As(err, &refused) && refused.Code == shop.CodeInvalid {
	// refused.Fields says per field what is wrong, in the language asked.
}
http.Redirect(w, r, started.URL, http.StatusSeeOther)

// The thank-you page: has the payment come in?
state, err := client.Order(ctx, started.Order)
if state.Paid { … }
```

## The customer's page

A customer signs in without a password. Shop mails a link to the channel's
customer page with `?code=…`, and the storefront turns that code into a
session. Keep the session on the server, or in a cookie that scripts cannot
read. `shop.Cookies` does that: HttpOnly, Secure and SameSite=Lax.

```go
var cookies shop.Cookies // the cookie shop_customer on the whole site

// The form: mail a link. The answer is the same for every address, so
// nobody learns who is a customer.
err := client.RequestSignInLink(ctx, email)

// The link lands on the customer page with ?code=…
session, err := client.SignIn(ctx, r.URL.Query().Get("code"))
cookies.Set(w, session)

// Later requests.
me, err := client.Me(ctx, cookies.Get(r))
if shop.IsCode(err, shop.CodeSession) {
	// not (or no longer) signed in: show the form again
}

client.CancelSubscription(ctx, cookies.Get(r), me.Subscriptions[0].ID)
client.ChangeSubscription(ctx, cookies.Get(r), id, shop.ChangeInput{Product: "toolbox-business", Term: shop.Year})
pdf, name, err := client.InvoicePDF(ctx, cookies.Get(r), me.Invoices[0].ID)
address, err := client.PaymentMethodURL(ctx, cookies.Get(r)) // the provider's page

client.SignOut(ctx, cookies.Get(r))
cookies.Clear(w)
```

A smaller package waits until the customer's team fits in it. If it does
not fit, the change gives `CodeDoesNotFit`, and `Error.Misfits` says what
is too much.

## Errors

Every refusal of the API is a `*shop.Error`. It has the HTTP status, a
`Code` to act on, and a `Message` for the person, in the language asked.
The codes are constants (`shop.CodeInvalid`, `shop.CodeNotFound`,
`shop.CodeSession`, `shop.CodeTooMany` with `RetryAfter`, …), and
`shop.IsCode(err, code)` checks one.

## Testing a storefront

Package `shoptest` is a Shop in memory. It sells the Toolbox and a licence,
and pays an order when the test says so:

```go
srv := shoptest.New()
defer srv.Close()

client := srv.Client() // or shop.New(shoptest.SecretKey, shop.WithBaseURL(srv.BaseURL()))
started, _ := client.CreateOrder(ctx, order)
srv.Pay(started.Order)

client.RequestSignInLink(ctx, order.Email)
session, _ := client.SignIn(ctx, srv.Code(order.Email))
```

A browser in a test can open `started.URL`: the page pays and goes back to
the channel's site.

## The contract

`openapi.json` is the contract of the API (OpenAPI 3.1). It is the same
file as Shop's own, and this client's tests check that:

- every type follows it, field for field;
- every operation has a method;
- every answer, from `shoptest` and from a real Shop, holds to it.

Changes that would break a storefront come in `/api/v2`. Until the client
reaches v1.0.0, its own API may still change in a minor version.

## Development

```sh
task check      # format, lint, tests with -race
task test:shop  # against a real Shop: shop-dev on http://127.0.0.1:7901 (SHOP_DEV_URL)
```

## Licence

MIT, see [LICENSE](LICENSE).
