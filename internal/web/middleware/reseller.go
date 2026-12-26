package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
)

type resellerRerouteCtxKey struct{}

// WithResellerReroute attaches an internal, unforgeable reseller reroute marker
// to the request context before engine.ServeHTTP re-dispatches a /portal/* URL.
func WithResellerReroute(ctx context.Context, basePath string) context.Context {
	return context.WithValue(ctx, resellerRerouteCtxKey{}, basePath)
}

// ResellerRerouteBasePath returns the internally assigned reseller base path
// and true only when the current request was re-dispatched by engine.NoRoute.
func ResellerRerouteBasePath(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	v, ok := ctx.Value(resellerRerouteCtxKey{}).(string)
	if !ok || v == "" {
		return "", false
	}
	return v, true
}

func portalBasePath(mainBasePath string) string {
	trimmedMain := strings.Trim(mainBasePath, "/")
	if trimmedMain == "" {
		return "/portal/"
	}
	return "/" + trimmedMain + "/portal/"
}

func ResellerPathMiddleware(mainBasePath string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Never trust client-supplied internal routing headers.
		if _, isInternal := ResellerRerouteBasePath(c.Request.Context()); !isInternal {
			c.Request.Header.Del("X-Reseller-Redirected")
			c.Request.Header.Del("X-Reseller-Base-Path")
		}

		reqPath := c.Request.URL.Path
		if reqPath == "/" || reqPath == "" {
			return
		}
		// Normalize paths for comparison
		trimmedMain := strings.Trim(mainBasePath, "/")
		segments := strings.Split(strings.Trim(reqPath, "/"), "/")
		if len(segments) == 0 {
			return
		}
		// If mainBasePath is not root, skip the main base path segment
		startIndex := 0
		if trimmedMain != "" && segments[0] == trimmedMain {
			startIndex = 1
		}
		if len(segments) <= startIndex {
			return
		}
		webPath := segments[startIndex]
		if strings.EqualFold(webPath, "portal") {
			c.Set("base_path", portalBasePath(mainBasePath))
			c.Set("is_reseller", true)
			c.Set("reseller_web_path", "portal")
			return
		}

		// Reserved segments that are NOT resellers
		reserved := map[string]bool{
			"panel": true, "assets": true, "api": true, "login": true, "logout": true,
			"portal": true, "csrf-token": true, "getTwoFactorEnable": true,
			"ws": true, "sub": true, "sponsors": true, "icons": true,
			"manifest.webmanifest": true, "pwa-register.js": true, "service-worker.js": true,
		}
		if reserved[webPath] {
			return
		}
		var admin model.ResellerAdmin
		db := database.GetDB()
		if db == nil {
			return
		}
		if err := db.Where("LOWER(web_path) = LOWER(?)", webPath).First(&admin).Error; err == nil {
			if !admin.Enable {
				return
			}
			// Redirect legacy custom reseller web paths to the unified /portal login.
			target := strings.TrimSuffix(portalBasePath(mainBasePath), "/")
			c.Header("Cache-Control", "no-store")
			c.Redirect(http.StatusTemporaryRedirect, target)
			c.Abort()
			return
		}
	}
}
