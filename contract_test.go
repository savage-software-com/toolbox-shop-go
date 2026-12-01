package shop_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	shop "github.com/savage-software-com/toolbox-shop-go"
)

// The contract, openapi.json, is Shop's own: the types and methods of the
// client must follow it, and every answer the tests get, from shoptest or
// from a real Shop, is checked against it.

type openAPI struct {
	Paths      map[string]map[string]operation `json:"paths"`
	Components struct {
		Schemas   map[string]*schema   `json:"schemas"`
		Responses map[string]*response `json:"responses"`
	} `json:"components"`
}

type operation struct {
	ID        string               `json:"operationId"`
	Responses map[string]*response `json:"responses"`
}

type response struct {
	Ref     string                              `json:"$ref"`
	Content map[string]struct{ Schema *schema } `json:"content"`
}

type schema struct {
	Ref                  string             `json:"$ref"`
	Type                 any                `json:"type"`
	Format               string             `json:"format"`
	Enum                 []any              `json:"enum"`
	Properties           map[string]*schema `json:"properties"`
	Required             []string           `json:"required"`
	AdditionalProperties json.RawMessage    `json:"additionalProperties"`
	Items                *schema            `json:"items"`
}

var (
	contractOnce sync.Once
	contract     openAPI
)

func loadContract(t *testing.T) *openAPI {
	t.Helper()

	contractOnce.Do(func() {
		data, err := os.ReadFile("openapi.json")
		if err == nil {
			err = json.Unmarshal(data, &contract)
		}

		if err != nil {
			panic("openapi.json: " + err.Error())
		}
	})

	return &contract
}

// The Go types have the fields of the contract's schemas, no more, no less.
func TestTheTypesFollowTheContract(t *testing.T) {
	c := loadContract(t)

	types := map[string]any{
		"Channel": shop.Channel{}, "Price": shop.Price{}, "Grant": shop.Grant{}, "Category": shop.Category{},
		"Offer": shop.Offer{}, "Offers": shop.Offers{}, "OrderInput": shop.OrderInput{}, "Quote": shop.Quote{},
		"OrderStarted": shop.OrderStarted{}, "OrderState": shop.OrderState{}, "Session": shop.Session{},
		"Customer": shop.Customer{}, "PendingChange": shop.PendingChange{}, "Subscription": shop.Subscription{},
		"Purchase": shop.Purchase{}, "Invoice": shop.Invoice{}, "Me": shop.Me{}, "ChangePlan": shop.ChangePlan{},
		"ChangeOptions": shop.ChangeOptions{}, "ChangeInput": shop.ChangeInput{}, "Problem": shop.Error{},
	}

	// Bodies of one field, which the client builds or reads in place.
	inline := []string{"LinkSent", "EmailInput", "CodeInput", "PaymentMethodPage"}

	for name, s := range c.Components.Schemas {
		v, ok := types[name]
		if !ok {
			if !slices.Contains(inline, name) {
				t.Errorf("the schema %s has no Go type", name)
			}

			continue
		}

		fields := map[string]bool{}

		for _, f := range reflect.VisibleFields(reflect.TypeOf(v)) {
			tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if tag == "" || tag == "-" {
				continue
			}

			fields[tag] = true

			if _, ok := s.Properties[tag]; !ok {
				t.Errorf("%s.%s (%s) is not in the contract", name, f.Name, tag)
			}
		}

		for property := range s.Properties {
			if !fields[property] {
				t.Errorf("the contract's %s.%s has no field in shop.%s", name, property, reflect.TypeOf(v).Name())
			}
		}
	}
}

// methods are the Client's method for each operation of the contract.
var methods = map[string]string{
	"listOffers": "Offers", "getOffer": "Offer", "createQuote": "Quote", "createOrder": "CreateOrder",
	"getOrder": "Order", "requestSignInLink": "RequestSignInLink", "createSession": "SignIn",
	"deleteSession": "SignOut", "getMe": "Me", "cancelSubscription": "CancelSubscription",
	"resumeSubscription": "ResumeSubscription", "getChangeOptions": "ChangeOptions",
	"changeSubscription": "ChangeSubscription", "cancelChange": "CancelChange",
	"paymentMethodPage": "PaymentMethodURL", "getInvoicePDF": "InvoicePDF",
}

// Every operation of the contract has a method of the Client.
func TestEveryOperationHasAMethod(t *testing.T) {
	c := loadContract(t)
	client := reflect.TypeOf(&shop.Client{})

	for path, ops := range c.Paths {
		for method, op := range ops {
			name, ok := methods[op.ID]
			if !ok {
				t.Errorf("%s %s (%s) has no method of the client", strings.ToUpper(method), path, op.ID)

				continue
			}

			if _, ok := client.MethodByName(name); !ok {
				t.Errorf("%s: the client has no method %s", op.ID, name)
			}
		}
	}
}

// checking is an http.RoundTripper that checks every answer of the API
// against the contract.
type checking struct {
	t    *testing.T
	next http.RoundTripper
	base string
}

func checked(t *testing.T, base string) *http.Client {
	t.Helper()

	return &http.Client{Transport: checking{t: t, next: http.DefaultTransport, base: base}, Timeout: 30 * time.Second}
}

func (c checking) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := c.next.RoundTrip(r)
	if err != nil {
		return resp, err
	}

	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if err != nil {
		return nil, err
	}

	resp.Body = io.NopCloser(bytes.NewReader(body))

	path := r.URL.Path
	if u, err := url.Parse(c.base); err == nil {
		path = strings.TrimPrefix(path, u.Path)
	}

	checkContract(c.t, r.Method, path, resp.StatusCode, resp.Header, string(body))

	return resp, nil
}

func (c *openAPI) template(path string) (string, bool) {
	parts := strings.Split(path, "/")

	for tmpl := range c.Paths {
		want := strings.Split(tmpl, "/")
		if len(want) != len(parts) {
			continue
		}

		match := true

		for i := range want {
			if !strings.HasPrefix(want[i], "{") && want[i] != parts[i] {
				match = false

				break
			}
		}

		if match {
			return tmpl, true
		}
	}

	return "", false
}

func checkContract(t *testing.T, method, path string, status int, header http.Header, body string) {
	t.Helper()

	c := loadContract(t)

	tmpl, ok := c.template(path)
	if !ok {
		t.Errorf("contract: %s %s is not in openapi.json", method, path)

		return
	}

	op, ok := c.Paths[tmpl][strings.ToLower(method)]
	if !ok {
		t.Errorf("contract: %s %s is not in openapi.json", method, tmpl)

		return
	}

	where := fmt.Sprintf("contract: %s %s → %d", method, tmpl, status)

	answer, ok := op.Responses[strconv.Itoa(status)]
	if !ok {
		t.Errorf("%s: status not in the contract (%s)", where, body)

		return
	}

	if answer.Ref != "" {
		answer = c.Components.Responses[strings.TrimPrefix(answer.Ref, "#/components/responses/")]
	}

	if len(answer.Content) == 0 {
		if body != "" {
			t.Errorf("%s: the contract has no body, the API sent %q", where, body)
		}

		return
	}

	kind, _, _ := strings.Cut(header.Get("Content-Type"), ";")

	content, ok := answer.Content[kind]
	if !ok {
		t.Errorf("%s: media type %q not in the contract", where, kind)

		return
	}

	if kind != "application/json" {
		return
	}

	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.UseNumber()

	var v any
	if err := decoder.Decode(&v); err != nil {
		t.Errorf("%s: not JSON: %v", where, err)

		return
	}

	for _, problem := range c.validate(content.Schema, v, "$") {
		t.Errorf("%s: %s", where, problem)
	}
}

func (c *openAPI) validate(s *schema, v any, where string) []string {
	for s != nil && s.Ref != "" {
		s = c.Components.Schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
	}

	if s == nil {
		return []string{where + ": no schema"}
	}

	if problem := validType(s, v, where); problem != "" {
		return []string{problem}
	}

	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(e any) bool { return fmt.Sprint(e) == fmt.Sprint(v) }) {
		return []string{fmt.Sprintf("%s: %v is not one of %v", where, v, s.Enum)}
	}

	switch value := v.(type) {
	case string:
		return validFormat(s.Format, value, where)
	case []any:
		var problems []string

		for i, item := range value {
			problems = append(problems, c.validate(s.Items, item, fmt.Sprintf("%s[%d]", where, i))...)
		}

		return problems
	case map[string]any:
		return c.validObject(s, value, where)
	}

	return nil
}

func validType(s *schema, v any, where string) string {
	var types []string

	switch t := s.Type.(type) {
	case string:
		types = []string{t}
	case []any:
		for _, one := range t {
			types = append(types, fmt.Sprint(one))
		}
	}

	if len(types) == 0 {
		return ""
	}

	got := "null"

	switch value := v.(type) {
	case string:
		got = "string"
	case bool:
		got = "boolean"
	case json.Number:
		got = "number"
		if _, err := value.Int64(); err == nil {
			got = "integer"
		}
	case []any:
		got = "array"
	case map[string]any:
		got = "object"
	}

	if slices.Contains(types, got) || (got == "integer" && slices.Contains(types, "number")) {
		return ""
	}

	return fmt.Sprintf("%s: %s, the contract says %v", where, got, types)
}

func validFormat(format, value, where string) []string {
	switch format {
	case "date-time":
		if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
			return []string{fmt.Sprintf("%s: %q is no RFC 3339 time", where, value)}
		}
	case "uri":
		if u, err := url.Parse(value); err != nil || u.Scheme == "" || u.Host == "" {
			return []string{fmt.Sprintf("%s: %q is no absolute URL", where, value)}
		}
	}

	return nil
}

func (c *openAPI) validObject(s *schema, value map[string]any, where string) []string {
	var problems []string

	for _, name := range s.Required {
		if _, ok := value[name]; !ok {
			problems = append(problems, fmt.Sprintf("%s: %q is required", where, name))
		}
	}

	closed := bytes.Equal(bytes.TrimSpace(s.AdditionalProperties), []byte("false"))

	var extra *schema
	if !closed && len(s.AdditionalProperties) > 0 && s.AdditionalProperties[0] == '{' {
		extra = &schema{}
		_ = json.Unmarshal(s.AdditionalProperties, extra)
	}

	for name, field := range value {
		if property, ok := s.Properties[name]; ok {
			problems = append(problems, c.validate(property, field, where+"."+name)...)

			continue
		}

		switch {
		case closed:
			problems = append(problems, fmt.Sprintf("%s: %q is not in the contract", where, name))
		case extra != nil:
			problems = append(problems, c.validate(extra, field, where+"."+name)...)
		}
	}

	return problems
}
