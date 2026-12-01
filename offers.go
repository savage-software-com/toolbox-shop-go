package shop

import (
	"context"
	"net/http"
	"net/url"
)

// Offers is the channel of the key and what it sells.
func (c *Client) Offers(ctx context.Context) (*Offers, error) {
	var out Offers

	_, err := c.do(ctx, call{method: http.MethodGet, path: "/offers"}, &out)

	return &out, err
}

// Offer is one product the channel sells, by its code; also one of a
// category on offer.
func (c *Client) Offer(ctx context.Context, product string) (*Offer, error) {
	var out Offer

	_, err := c.do(ctx, call{method: http.MethodGet, path: "/offers/" + url.PathEscape(product)}, &out)

	return &out, err
}

// Quote is what in would cost this buyer now: the discount of a code, and
// the VAT after VIES. Quote.Problems says what would make the order fail.
func (c *Client) Quote(ctx context.Context, in OrderInput) (*Quote, error) {
	var out Quote

	_, err := c.do(ctx, call{method: http.MethodPost, path: "/quotes", body: in}, &out)

	return &out, err
}

// CreateOrder begins an order. Send the customer to OrderStarted.URL: the
// provider's payment page, or for Gratis (NextDone) the thank-you page.
// What is wrong comes as an Error with CodeInvalid and Fields.
func (c *Client) CreateOrder(ctx context.Context, in OrderInput) (*OrderStarted, error) {
	var out OrderStarted

	_, err := c.do(ctx, call{method: http.MethodPost, path: "/orders", body: in}, &out)

	return &out, err
}

// Order is how an order stands, for the thank-you page: OrderState.Paid
// once the payment came in.
func (c *Client) Order(ctx context.Context, id string) (*OrderState, error) {
	var out OrderState

	_, err := c.do(ctx, call{method: http.MethodGet, path: "/orders/" + url.PathEscape(id)}, &out)

	return &out, err
}
