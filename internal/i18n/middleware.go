package i18n

import (
	"context"
	"net/http"
	"slices"
)

// contextKey is used for storing values in request context.
type contextKey string

const (
	// LocalizerKey is the context key for the localizer.
	LocalizerKey contextKey = "i18n.localizer"
)

// languageCookie is where the page keeps the language it shows
// (ui/src/i18n/index.ts). Links, downloads and event streams cannot carry a header.
const languageCookie = "seed_language"

// requestLanguage is the language the page shows, or what the client prefers when
// the request is not the page's. The cookie counts only when it names a language
// Seed has, so its value goes no further.
func requestLanguage(r *http.Request) string {
	if c, err := r.Cookie(languageCookie); err == nil && slices.Contains(GetSupportedLanguages(), c.Value) {
		return c.Value
	}
	return r.Header.Get("Accept-Language")
}

// Middleware creates HTTP middleware that attaches a Localizer for the request's
// language to the request context.
//
// Usage:
//
//	router.Use(i18n.Middleware())
//
//	func handler(w http.ResponseWriter, r *http.Request) {
//	    localizer := i18n.FromContext(r.Context())
//	    msg := localizer.T("errors.auth.invalidCredentials")
//	}
func Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), LocalizerKey, NewLocalizer(requestLanguage(r)))

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// FromContext retrieves the Localizer from the request context.
// Returns a default English localizer if not found.
func FromContext(ctx context.Context) *Localizer {
	if localizer, ok := ctx.Value(LocalizerKey).(*Localizer); ok {
		return localizer
	}
	return NewLocalizer(DefaultLanguage)
}

// FromRequest is a convenience function to get the Localizer from an HTTP request.
func FromRequest(r *http.Request) *Localizer {
	return FromContext(r.Context())
}
