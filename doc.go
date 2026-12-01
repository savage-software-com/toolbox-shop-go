// Package shop is the Go client of the storefront API of Shop, the sales
// tool of the Savage Software Toolbox: what a channel sells, a price for
// this buyer, an order and its payment page, and the customer's own page
// (sign in by mail, subscriptions, invoices).
//
// A storefront's server talks to Shop with the channel's secret key:
//
//	client, err := shop.New(os.Getenv("SHOP_SECRET_KEY"))
//	offers, err := client.Offers(ctx)
//
//	started, err := client.CreateOrder(shop.WithLanguage(ctx, "it"), shop.OrderInput{
//		Product: "toolbox-small", Term: shop.Year, Company: "Bakkerij Mol", Country: "NL", …,
//		AcceptTerms: true,
//	})
//	http.Redirect(w, r, started.URL, http.StatusSeeOther) // the provider's payment page
//
// Errors of the API are *Error, with a Code to act on (CodeInvalid with
// Fields, CodeSession when a customer must sign in again, …).
//
// Package shoptest is a Shop in memory, to test a storefront without a
// network. The contract the client follows is openapi.json in this
// repository, the same as Shop's own.
package shop
