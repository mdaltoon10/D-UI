package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/dbtest"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"github.com/mdaltoon10/D-UI/v3/internal/util/crypto"
	"github.com/mdaltoon10/D-UI/v3/internal/web/global"
	"github.com/mdaltoon10/D-UI/v3/internal/web/service"
	"github.com/mdaltoon10/D-UI/v3/internal/web/service/panel"
)

func newPortalTestServer(t *testing.T, basePath string) (*httptest.Server, *panel.AdminService, *panel.UserService) {
	t.Helper()
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))

	var settingSvc service.SettingService
	if err := settingSvc.SetBasePath(basePath); err != nil {
		t.Fatalf("SetBasePath(%q): %v", basePath, err)
	}
	service.InvalidateSettingKey("webBasePath")

	db := database.GetDB()
	ownerPass, err := crypto.HashPasswordAsBcrypt("owner-pass-123")
	if err != nil {
		t.Fatalf("hash owner password: %v", err)
	}
	var existingOwner model.User
	if err := db.First(&existingOwner).Error; err == nil {
		existingOwner.Username = "MainOwner"
		existingOwner.Password = ownerPass
		if err := db.Save(&existingOwner).Error; err != nil {
			t.Fatalf("update owner: %v", err)
		}
	} else {
		if err := db.Create(&model.User{Username: "MainOwner", Password: ownerPass}).Error; err != nil {
			t.Fatalf("create owner: %v", err)
		}
	}

	adminSvc := &panel.AdminService{}
	userSvc := &panel.UserService{}
	resellerPass, err := crypto.HashPasswordAsBcrypt("reseller-pass-456")
	if err != nil {
		t.Fatalf("hash reseller password: %v", err)
	}
	if err := adminSvc.AddAdmin(&model.ResellerAdmin{
		Remark:      "Dealer One",
		Username:    "DealerOne",
		Password:    resellerPass,
		RawPassword: "reseller-pass-456",
		WebPath:     "legacy123",
		Enable:      true,
	}); err != nil {
		t.Fatalf("AddAdmin: %v", err)
	}

	previous := global.GetWebServer()
	s := NewServer(nil)
	s.cron = cron.New(cron.WithLocation(time.Local), cron.WithSeconds())
	global.SetWebServer(s)
	t.Cleanup(func() {
		s.cancel()
		global.SetWebServer(previous)
	})

	engine, err := s.initRouter()
	if err != nil {
		t.Fatalf("initRouter: %v", err)
	}

	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)
	return srv, adminSvc, userSvc
}

func newCookieClient(t *testing.T, maxRedirects int) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				t.Errorf("too many redirects (%d) ending at %s", len(via), req.URL.Path)
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

func fetchPortalCSRFToken(t *testing.T, client *http.Client, url string) string {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s status=%d body=%s", url, resp.StatusCode, string(body))
	}
	var out struct {
		Success bool   `json:"success"`
		Obj     string `json:"obj"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode csrf response from %s: %v", url, err)
	}
	if !out.Success || out.Obj == "" {
		t.Fatalf("empty csrf token from %s: %+v", url, out)
	}
	return out.Obj
}

func postJSON(t *testing.T, client *http.Client, url, csrf string, payload any, extraHeaders map[string]string) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode POST %s response (status %d): %v", url, resp.StatusCode, err)
	}
	return resp.StatusCode, body
}

func TestPortalLoginAndNoRedirectLoop(t *testing.T) {
	for _, basePath := range []string{"/", "/MgOuhPZ92omZwbsPqP/"} {
		t.Run("basePath="+basePath, func(t *testing.T) {
			srv, adminSvc, userSvc := newPortalTestServer(t, basePath)
			trimmed := strings.TrimSuffix(basePath, "/")
			expectedPortalBase := basePath + "portal/"

			// Duplicate username checks across master and resellers (case-insensitive + whitespace).
			passHash, _ := crypto.HashPasswordAsBcrypt("another-pass")
			if err := adminSvc.AddAdmin(&model.ResellerAdmin{
				Remark:      "Dup Owner",
				Username:    "  mainowner  ",
				Password:    passHash,
				RawPassword: "another-pass",
				Enable:      true,
			}); err == nil {
				t.Fatal("expected AddAdmin to reject master admin username duplicate")
			}
			if err := adminSvc.AddAdmin(&model.ResellerAdmin{
				Remark:      "Dup Dealer",
				Username:    "  DEALERONE ",
				Password:    passHash,
				RawPassword: "another-pass",
				Enable:      true,
			}); err == nil {
				t.Fatal("expected AddAdmin to reject duplicate reseller username")
			}
			if err := userSvc.UpdateFirstUser(" dealerone ", "new-owner-pass"); err == nil {
				t.Fatal("expected UpdateFirstUser to reject username already used by a reseller")
			}

			client := newCookieClient(t, 5)

			// 1. Root chooser page loads cleanly without reseller flag.
			rootResp, err := client.Get(srv.URL + basePath)
			if err != nil {
				t.Fatalf("GET root: %v", err)
			}
			rootBody, _ := io.ReadAll(rootResp.Body)
			rootResp.Body.Close()
			if rootResp.StatusCode != http.StatusOK {
				t.Fatalf("GET %s status=%d", basePath, rootResp.StatusCode)
			}
			if strings.Contains(string(rootBody), "window.X_UI_IS_RESELLER=true") {
				t.Fatalf("root login page unexpectedly set X_UI_IS_RESELLER=true")
			}

			// 2. Direct /portal and /portal/ both resolve to 200 OK with reseller context.
			for _, portalURL := range []string{trimmed + "/portal", trimmed + "/portal/"} {
				resp, err := client.Get(srv.URL + portalURL)
				if err != nil {
					t.Fatalf("GET %s: %v", portalURL, err)
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("GET %s status=%d", portalURL, resp.StatusCode)
				}
				if !strings.Contains(string(body), `window.X_UI_IS_RESELLER=true`) {
					t.Fatalf("GET %s missing X_UI_IS_RESELLER=true", portalURL)
				}
				if !strings.Contains(string(body), `window.X_UI_BASE_PATH="`+expectedPortalBase+`"`) {
					t.Fatalf("GET %s unexpected X_UI_BASE_PATH in body", portalURL)
				}
			}

			// 3. Legacy custom reseller web path redirects cleanly to unified /portal.
			legacyResp, err := client.Get(srv.URL + trimmed + "/legacy123/")
			if err != nil {
				t.Fatalf("GET legacy path: %v", err)
			}
			legacyResp.Body.Close()
			if legacyResp.StatusCode != http.StatusOK || !strings.HasSuffix(legacyResp.Request.URL.Path, "/portal") {
				t.Fatalf("legacy redirect ended at status=%d path=%s", legacyResp.StatusCode, legacyResp.Request.URL.Path)
			}

			// 4. Reseller CSRF endpoint returns JSON instead of redirecting.
			portalCSRF := fetchPortalCSRFToken(t, client, srv.URL+trimmed+"/portal/csrf-token")
			rootCSRF := fetchPortalCSRFToken(t, client, srv.URL+trimmed+"/csrf-token")

			// 5. Wrong portal enforcement: owner cannot log in via reseller portal, reseller cannot log in via owner form.
			_, ownerOnPortal := postJSON(t, client, srv.URL+trimmed+"/login", rootCSRF, map[string]any{
				"username":         "MainOwner",
				"password":         "owner-pass-123",
				"isResellerPortal": true,
				"portalWebPath":    "portal",
			}, nil)
			if ownerOnPortal["success"] == true {
				t.Fatalf("owner should not log in via reseller portal: %+v", ownerOnPortal)
			}

			_, resellerOnOwner := postJSON(t, client, srv.URL+trimmed+"/login", rootCSRF, map[string]any{
				"username":         "DealerOne",
				"password":         "reseller-pass-456",
				"isResellerPortal": false,
			}, nil)
			if resellerOnOwner["success"] == true {
				t.Fatalf("reseller should not log in via owner form: %+v", resellerOnOwner)
			}

			// 6. Reseller login works via both /login (with spoofed headers ignored) and /portal/login,
			//    with case-insensitive trimmed username.
			status, loginResp := postJSON(t, client, srv.URL+trimmed+"/portal/login", portalCSRF, map[string]any{
				"username":         "  dealerone  ",
				"password":         "reseller-pass-456",
				"isResellerPortal": true,
				"portalWebPath":    "portal",
			}, map[string]string{
				"X-Reseller-Redirected": "true",
				"X-Reseller-Base-Path":  "/evil/",
			})
			if status != http.StatusOK || loginResp["success"] != true {
				t.Fatalf("reseller login failed: status=%d resp=%+v", status, loginResp)
			}

			// 7. Authenticated reseller hits /portal/panel/, /portal/panel, /portal/panel/clients, and /portal — zero redirect loops!
			for _, target := range []string{
				trimmed + "/portal/panel/",
				trimmed + "/portal/panel",
				trimmed + "/portal/panel/clients",
				trimmed + "/portal",
				trimmed + "/portal/",
			} {
				resp, err := client.Get(srv.URL + target)
				if err != nil {
					t.Fatalf("GET %s after reseller login: %v", target, err)
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("GET %s after reseller login status=%d", target, resp.StatusCode)
				}
				html := string(body)
				if !strings.Contains(html, `window.X_UI_BASE_PATH="`+expectedPortalBase+`"`) {
					t.Fatalf("GET %s missing expected X_UI_BASE_PATH=%q", target, expectedPortalBase)
				}
				if !strings.Contains(html, `window.X_UI_IS_RESELLER=true`) {
					t.Fatalf("GET %s missing X_UI_IS_RESELLER=true", target)
				}
				if !strings.Contains(html, `window.X_UI_RESELLER_USER="DealerOne"`) {
					t.Fatalf("GET %s missing X_UI_RESELLER_USER", target)
				}
			}
		})
	}
}
