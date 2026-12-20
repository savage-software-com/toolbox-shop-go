package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is where the storefront API of Shop lives.
const DefaultBaseURL = "https://shop.savage-software.com/api/v1"

// Version is the version of this client, sent in its User-Agent.
const Version = "0.1.0"

// customerHeader carries a signed-in customer's session.
const customerHeader = "Shop-Customer"

// Client talks to the storefront API with a key of a channel. It is safe
// for use by several goroutines.
type Client struct {
	key      string
	baseURL  string
	http     *http.Client
	language string
	agent    string
}

// Option changes a Client made by New.
type Option func(*Client)

// WithBaseURL has the client talk to another Shop, such as a local one:
// http://127.0.0.1:7901/api/v1.
func WithBaseURL(address string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(address, "/") }
}

// WithHTTPClient has the client send its requests with h.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.http = h }
}

// WithDefaultLanguage is the language of names and messages when a request
// does not ask for one (WithLanguage), such as da. The products' names come
// in it when the team has it (chosen at Account), otherwise in the team's
// main language; Shop's own messages in nl, en or it, otherwise in Dutch.
func WithDefaultLanguage(lang string) Option {
	return func(c *Client) { c.language = lang }
}

// WithUserAgent puts the storefront's name before the client's in the
// User-Agent header.
func WithUserAgent(agent string) Option {
	return func(c *Client) { c.agent = agent + " " + c.agent }
}

// New is a client with key, a key of the channel: shop_sk_… on a server
// (needed for the customer's part), shop_pk_… only for what a browser may
// do.
func New(key string, options ...Option) (*Client, error) {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, "shop_sk_") && !strings.HasPrefix(key, "shop_pk_") {
		return nil, errors.New("shop: a key of a channel begins with shop_sk_ or shop_pk_")
	}

	c := &Client{
		key: key, baseURL: DefaultBaseURL, http: &http.Client{Timeout: 30 * time.Second},
		agent: "toolbox-shop-go/" + Version,
	}

	for _, o := range options {
		o(c)
	}

	return c, nil
}

// Secret reports whether the client has the channel's secret key.
func (c *Client) Secret() bool { return strings.HasPrefix(c.key, "shop_sk_") }

type languageKey struct{}

// WithLanguage asks for names and messages in lang, such as da, for the
// requests made with ctx (see WithDefaultLanguage).
func WithLanguage(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

// call is one request: its method, path, body and the customer's session.
type call struct {
	method  string
	path    string
	query   url.Values
	body    any
	session string
}

// do sends a request and decodes the JSON answer into out, or gives the
// answer's body when out is a *[]byte.
func (c *Client) do(ctx context.Context, req call, out any) (http.Header, error) {
	address := c.baseURL + req.path
	if len(req.query) > 0 {
		address += "?" + req.query.Encode()
	}

	var body io.Reader

	if req.body != nil {
		payload, err := json.Marshal(req.body)
		if err != nil {
			return nil, fmt.Errorf("shop: %w", err)
		}

		body = bytes.NewReader(payload)
	}

	r, err := http.NewRequestWithContext(ctx, req.method, address, body)
	if err != nil {
		return nil, fmt.Errorf("shop: %w", err)
	}

	c.headers(ctx, r, req)

	resp, err := c.http.Do(r)
	if err != nil {
		return nil, fmt.Errorf("shop: %s %s: %w", req.method, req.path, err)
	}

	defer func() { _ = resp.Body.Close() }()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("shop: %s %s: %w", req.method, req.path, err)
	}

	if resp.StatusCode >= http.StatusBadRequest {
		return resp.Header, apiError(resp, payload)
	}

	switch out := out.(type) {
	case nil:
	case *[]byte:
		*out = payload
	default:
		if err := json.Unmarshal(payload, out); err != nil {
			return resp.Header, fmt.Errorf("shop: %s %s: the answer is no JSON of the API: %w", req.method, req.path, err)
		}
	}

	return resp.Header, nil
}

func (c *Client) headers(ctx context.Context, r *http.Request, req call) {
	r.Header.Set("Authorization", "Bearer "+c.key)
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", c.agent)

	if req.body != nil {
		r.Header.Set("Content-Type", "application/json")
	}

	lang, _ := ctx.Value(languageKey{}).(string)
	if lang == "" {
		lang = c.language
	}

	if lang != "" {
		r.Header.Set("Accept-Language", lang)
	}

	if req.session != "" {
		r.Header.Set(customerHeader, req.session)
	}
}

// apiError is the Error of an answer with a status of 400 or more.
func apiError(resp *http.Response, payload []byte) error {
	e := &Error{StatusCode: resp.StatusCode}

	if kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); kind != "application/json" ||
		json.Unmarshal(payload, e) != nil || e.Code == "" {
		e.Code, e.Message = "", strings.TrimSpace(string(payload))
		if e.Message == "" {
			e.Message = resp.Status
		}
	}

	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
		e.RetryAfter = time.Duration(seconds) * time.Second
	}

	return e
}

// needSecret refuses a call of the customer's part with a public key.
func (c *Client) needSecret() error {
	if !c.Secret() {
		return ErrSecretKey
	}

	return nil
}
