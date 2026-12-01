package shop

import (
	"context"
	"mime"
	"net/http"
	"net/url"
)

// The customer's part: a sign-in link by mail, a session for its code, and
// what the customer's page shows and does. Everything after the link needs
// the channel's secret key and the customer's session.

// RequestSignInLink mails a link to the channel's customer page, with
// ?code=, when the channel has a customer with email. It answers the same
// either way, so nobody learns who is a customer.
func (c *Client) RequestSignInLink(ctx context.Context, email string) error {
	_, err := c.do(ctx, call{method: http.MethodPost, path: "/customers/link", body: map[string]string{"email": email}}, nil)

	return err
}

// SignIn opens a session with the code of a sign-in link. The code works
// half an hour, the session a week.
func (c *Client) SignIn(ctx context.Context, code string) (*Session, error) {
	if err := c.needSecret(); err != nil {
		return nil, err
	}

	var out Session

	_, err := c.do(ctx, call{method: http.MethodPost, path: "/customers/sessions", body: map[string]string{"code": code}}, &out)

	return &out, err
}

// SignOut ends a session; forget it too (Cookies.Clear).
func (c *Client) SignOut(ctx context.Context, session string) error {
	if err := c.needSecret(); err != nil {
		return err
	}

	_, err := c.do(ctx, call{method: http.MethodDelete, path: "/customers/sessions/current", session: session}, nil)

	return err
}

// Me is the signed-in customer, with their subscriptions, purchases and
// invoices. An Error with CodeSession means: sign in again.
func (c *Client) Me(ctx context.Context, session string) (*Me, error) {
	if err := c.needSecret(); err != nil {
		return nil, err
	}

	var out Me

	_, err := c.do(ctx, call{method: http.MethodGet, path: "/me", session: session}, &out)

	return &out, err
}

func subscriptionPath(id, action string) string {
	return "/me/subscriptions/" + url.PathEscape(id) + action
}

// subscriptionCall posts action on the customer's subscription id, and
// gives the subscription as it is after.
func (c *Client) subscriptionCall(ctx context.Context, session, id, action string) (*Subscription, error) {
	if err := c.needSecret(); err != nil {
		return nil, err
	}

	var out Subscription

	_, err := c.do(ctx, call{method: http.MethodPost, path: subscriptionPath(id, action), session: session}, &out)

	return &out, err
}

// CancelSubscription has the subscription stop at the end of the period
// paid for; the customer gets a mail.
func (c *Client) CancelSubscription(ctx context.Context, session, id string) (*Subscription, error) {
	return c.subscriptionCall(ctx, session, id, "/cancel")
}

// ResumeSubscription undoes a cancellation before the end of the period.
func (c *Client) ResumeSubscription(ctx context.Context, session, id string) (*Subscription, error) {
	return c.subscriptionCall(ctx, session, id, "/resume")
}

// ChangeOptions are the products the subscription can change to; with
// preview, also what that change would do (ChangeOptions.Plan).
func (c *Client) ChangeOptions(ctx context.Context, session, id string, preview *ChangeInput) (*ChangeOptions, error) {
	if err := c.needSecret(); err != nil {
		return nil, err
	}

	req := call{method: http.MethodGet, path: subscriptionPath(id, "/change"), session: session}
	if preview != nil {
		req.query = url.Values{"product": {preview.Product}, "term": {string(preview.Term)}}
	}

	var out ChangeOptions

	_, err := c.do(ctx, req, &out)

	return &out, err
}

// ChangeSubscription changes the subscription to another product or term:
// bigger with the same term at once (the difference paid now), smaller or
// another term at the end of the period. When the team does not fit the
// smaller package, nothing changes: an Error with CodeDoesNotFit and
// Misfits.
func (c *Client) ChangeSubscription(ctx context.Context, session, id string, change ChangeInput) (*ChangePlan, error) {
	if err := c.needSecret(); err != nil {
		return nil, err
	}

	var out ChangePlan

	_, err := c.do(
		ctx,
		call{method: http.MethodPost, path: subscriptionPath(id, "/change"), body: change, session: session},
		&out,
	)

	return &out, err
}

// CancelChange lets go of a change planned for the end of the period.
func (c *Client) CancelChange(ctx context.Context, session, id string) (*Subscription, error) {
	return c.subscriptionCall(ctx, session, id, "/change/cancel")
}

// PaymentMethodURL is the provider's page where the customer changes how
// they pay; it sends them back to the channel's customer page.
func (c *Client) PaymentMethodURL(ctx context.Context, session string) (string, error) {
	if err := c.needSecret(); err != nil {
		return "", err
	}

	var out struct {
		URL string `json:"url"`
	}

	_, err := c.do(ctx, call{method: http.MethodPost, path: "/me/payment-method", session: session}, &out)

	return out.URL, err
}

// InvoicePDF is one of the customer's invoices or credit notes (Invoice.ID)
// as PDF, with its file name.
func (c *Client) InvoicePDF(ctx context.Context, session, id string) ([]byte, string, error) {
	if err := c.needSecret(); err != nil {
		return nil, "", err
	}

	var pdf []byte

	header, err := c.do(ctx, call{method: http.MethodGet, path: "/me/invoices/" + url.PathEscape(id) + "/pdf", session: session},
		&pdf)
	if err != nil {
		return nil, "", err
	}

	name := id + ".pdf"
	if _, params, err := mime.ParseMediaType(header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		name = params["filename"]
	}

	return pdf, name, nil
}
