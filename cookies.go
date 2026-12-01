package shop

import (
	"net/http"
	"time"
)

// Cookies keep a customer's session in a cookie the browser's scripts
// cannot read (HttpOnly), sent only over HTTPS unless Insecure, and only to
// this site (SameSite Lax). The zero value uses the name shop_customer on
// the whole site.
type Cookies struct {
	// Name is the cookie's name; shop_customer when empty.
	Name string
	// Path is where the cookie goes; / when empty.
	Path string
	// Domain is the cookie's domain; the site's host when empty.
	Domain string
	// Insecure lets the cookie go over plain HTTP, for a storefront on
	// http://localhost only.
	Insecure bool
}

func (k Cookies) name() string {
	if k.Name == "" {
		return "shop_customer"
	}

	return k.Name
}

func (k Cookies) path() string {
	if k.Path == "" {
		return "/"
	}

	return k.Path
}

// Set keeps s in the cookie until the session ends.
func (k Cookies) Set(w http.ResponseWriter, s *Session) {
	//nolint:gosec // HttpOnly and SameSite always; Secure unless Insecure, for http://localhost only.
	http.SetCookie(w, &http.Cookie{
		Name: k.name(), Value: s.Session, Path: k.path(), Domain: k.Domain, Expires: s.ExpiresAt,
		MaxAge: max(int(time.Until(s.ExpiresAt).Seconds()), 1), HttpOnly: true, Secure: !k.Insecure,
		SameSite: http.SameSiteLaxMode,
	})
}

// Get is the session in r's cookie, or "".
func (k Cookies) Get(r *http.Request) string {
	cookie, err := r.Cookie(k.name())
	if err != nil {
		return ""
	}

	return cookie.Value
}

// Clear forgets the session in the browser.
func (k Cookies) Clear(w http.ResponseWriter) {
	//nolint:gosec // as in Set
	http.SetCookie(w, &http.Cookie{
		Name: k.name(), Value: "", Path: k.path(), Domain: k.Domain, MaxAge: -1, HttpOnly: true, Secure: !k.Insecure,
		SameSite: http.SameSiteLaxMode,
	})
}
