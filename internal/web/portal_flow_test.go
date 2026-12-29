package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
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

			// 8. Reseller inbound scope enforcement:
			//    Seed 3 inbounds (2 assigned to DealerOne, 1 forbidden) and verify options,
			//    client creation with a specific subset, and attach/detach authorization.
			db := database.GetDB()
			var owner model.User
			if err := db.First(&owner).Error; err != nil {
				t.Fatalf("load owner: %v", err)
			}
			allowed1 := model.Inbound{UserId: owner.Id, Tag: "vless-allowed-1", Remark: "Allowed 1", Enable: true, Port: 21001, Protocol: model.VLESS, Settings: `{"clients":[]}`, StreamSettings: `{"network":"tcp"}`}
			allowed2 := model.Inbound{UserId: owner.Id, Tag: "vless-allowed-2", Remark: "Allowed 2", Enable: true, Port: 21002, Protocol: model.VLESS, Settings: `{"clients":[]}`, StreamSettings: `{"network":"tcp"}`}
			forbidden := model.Inbound{UserId: owner.Id, Tag: "vless-forbidden", Remark: "Forbidden", Enable: true, Port: 21003, Protocol: model.VLESS, Settings: `{"clients":[]}`, StreamSettings: `{"network":"tcp"}`}
			for _, ib := range []*model.Inbound{&allowed1, &allowed2, &forbidden} {
				if err := db.Create(ib).Error; err != nil {
					t.Fatalf("seed inbound %s: %v", ib.Tag, err)
				}
			}
			if err := db.Model(&model.ResellerAdmin{}).
				Where("LOWER(TRIM(username)) = LOWER(TRIM(?))", "DealerOne").
				Update("inbounds", strconv.Itoa(allowed1.Id)+","+strconv.Itoa(allowed2.Id)).Error; err != nil {
				t.Fatalf("assign reseller inbounds: %v", err)
			}

			optResp, err := client.Get(srv.URL + trimmed + "/portal/panel/api/inbounds/options")
			if err != nil {
				t.Fatalf("GET inbound options: %v", err)
			}
			var optEnvelope struct {
				Success bool `json:"success"`
				Obj     []struct {
					Id int `json:"id"`
				} `json:"obj"`
			}
			if err := json.NewDecoder(optResp.Body).Decode(&optEnvelope); err != nil {
				optResp.Body.Close()
				t.Fatalf("decode inbound options: %v", err)
			}
			optResp.Body.Close()
			if optResp.StatusCode != http.StatusOK || !optEnvelope.Success || len(optEnvelope.Obj) != 2 {
				t.Fatalf("unexpected inbound options: status=%d envelope=%+v", optResp.StatusCode, optEnvelope)
			}
			gotOptIDs := map[int]bool{}
			for _, o := range optEnvelope.Obj {
				gotOptIDs[o.Id] = true
			}
			if !gotOptIDs[allowed1.Id] || !gotOptIDs[allowed2.Id] || gotOptIDs[forbidden.Id] {
				t.Fatalf("unexpected allowed option IDs %+v", gotOptIDs)
			}

			panelCSRF := fetchPortalCSRFToken(t, client, srv.URL+trimmed+"/portal/panel/csrf-token")
			subsetEmail := "reseller-subset@test"
			addStatus, addBody := postJSON(t, client, srv.URL+trimmed+"/portal/panel/api/clients/add", panelCSRF, map[string]any{
				"client": map[string]any{
					"email":  subsetEmail,
					"id":     "11111111-1111-4111-8111-111111111111",
					"enable": true,
					"subId":  "reseller-sub-1",
				},
				"inboundIds": []int{allowed1.Id},
			}, nil)
			if addStatus != http.StatusOK || addBody["success"] != true {
				t.Fatalf("reseller create subset failed: status=%d body=%+v", addStatus, addBody)
			}
			var rec model.ClientRecord
			if err := db.Where("LOWER(email) = LOWER(?)", subsetEmail).First(&rec).Error; err != nil {
				t.Fatalf("load created client record: %v", err)
			}
			var attached []int
			if err := db.Model(&model.ClientInbound{}).Where("client_id = ?", rec.Id).Pluck("inbound_id", &attached).Error; err != nil {
				t.Fatalf("pluck attached inbounds: %v", err)
			}
			if len(attached) != 1 || attached[0] != allowed1.Id {
				t.Fatalf("expected client attached ONLY to [%d], got %v", allowed1.Id, attached)
			}

			for name, badIDs := range map[string][]int{
				"empty":     {},
				"forbidden": {forbidden.Id},
				"mixed":     {allowed1.Id, forbidden.Id},
			} {
				st, _ := postJSON(t, client, srv.URL+trimmed+"/portal/panel/api/clients/add", panelCSRF, map[string]any{
					"client": map[string]any{
						"email":  "bad-" + name + "@test",
						"id":     "22222222-2222-4222-8222-222222222222",
						"enable": true,
						"subId":  "bad-" + name,
					},
					"inboundIds": badIDs,
				}, nil)
				if st != http.StatusForbidden {
					t.Fatalf("expected 403 for reseller create (%s), got %d", name, st)
				}
			}

			attachBadStatus, _ := postJSON(t, client, srv.URL+trimmed+"/portal/panel/api/clients/"+subsetEmail+"/attach", panelCSRF, map[string]any{
				"inboundIds": []int{forbidden.Id},
			}, nil)
			if attachBadStatus != http.StatusForbidden {
				t.Fatalf("expected 403 attaching forbidden inbound, got %d", attachBadStatus)
			}
			attachOkStatus, attachOkBody := postJSON(t, client, srv.URL+trimmed+"/portal/panel/api/clients/"+subsetEmail+"/attach", panelCSRF, map[string]any{
				"inboundIds": []int{allowed2.Id},
			}, nil)
			if attachOkStatus != http.StatusOK || attachOkBody["success"] != true {
				t.Fatalf("expected attach allowed2 to succeed, got status=%d body=%+v", attachOkStatus, attachOkBody)
			}
			detachBadStatus, _ := postJSON(t, client, srv.URL+trimmed+"/portal/panel/api/clients/"+subsetEmail+"/detach", panelCSRF, map[string]any{
				"inboundIds": []int{forbidden.Id},
			}, nil)
			if detachBadStatus != http.StatusForbidden {
				t.Fatalf("expected 403 detaching forbidden inbound, got %d", detachBadStatus)
			}
			detachOkStatus, detachOkBody := postJSON(t, client, srv.URL+trimmed+"/portal/panel/api/clients/"+subsetEmail+"/detach", panelCSRF, map[string]any{
				"inboundIds": []int{allowed1.Id},
			}, nil)
			if detachOkStatus != http.StatusOK || detachOkBody["success"] != true {
				t.Fatalf("expected detach allowed1 to succeed, got status=%d body=%+v", detachOkStatus, detachOkBody)
			}

			// 9. Main-panel inbound attach candidates & selection must EXCLUDE reseller clients,
			//    keeping owner and reseller attach flows strictly separated.
			ownerClient := newCookieClient(t, 5)
			ownerCSRF := fetchPortalCSRFToken(t, ownerClient, srv.URL+trimmed+"/csrf-token")
			oStatus, oLogin := postJSON(t, ownerClient, srv.URL+trimmed+"/login", ownerCSRF, map[string]any{
				"username":         "MainOwner",
				"password":         "owner-pass-123",
				"isResellerPortal": false,
			}, nil)
			if oStatus != http.StatusOK || oLogin["success"] != true {
				t.Fatalf("owner login failed: status=%d resp=%+v", oStatus, oLogin)
			}
			ownerPanelCSRF := fetchPortalCSRFToken(t, ownerClient, srv.URL+trimmed+"/panel/csrf-token")
			mainEmail := "main-panel-only@test"
			mStatus, mBody := postJSON(t, ownerClient, srv.URL+trimmed+"/panel/api/clients/add", ownerPanelCSRF, map[string]any{
				"client": map[string]any{
					"email":  mainEmail,
					"id":     "33333333-3333-4333-8333-333333333333",
					"enable": true,
					"subId":  "main-sub-1",
				},
				"inboundIds": []int{allowed1.Id},
			}, nil)
			if mStatus != http.StatusOK || mBody["success"] != true {
				t.Fatalf("owner create client failed: status=%d body=%+v", mStatus, mBody)
			}
			candResp, err := ownerClient.Get(srv.URL + trimmed + "/panel/api/clients/attachCandidates?inboundIds=" + strconv.Itoa(forbidden.Id))
			if err != nil {
				t.Fatalf("GET attachCandidates: %v", err)
			}
			var candEnvelope struct {
				Success bool `json:"success"`
				Obj     struct {
					Total    int64 `json:"total"`
					Eligible int64 `json:"eligible"`
					Items    []struct {
						ID    int    `json:"id"`
						Email string `json:"email"`
					} `json:"items"`
				} `json:"obj"`
			}
			if err := json.NewDecoder(candResp.Body).Decode(&candEnvelope); err != nil {
				candResp.Body.Close()
				t.Fatalf("decode attachCandidates: %v", err)
			}
			candResp.Body.Close()
			if candResp.StatusCode != http.StatusOK || !candEnvelope.Success {
				t.Fatalf("attachCandidates failed: status=%d env=%+v", candResp.StatusCode, candEnvelope)
			}
			if candEnvelope.Obj.Total != 1 || candEnvelope.Obj.Eligible != 1 || len(candEnvelope.Obj.Items) != 1 || candEnvelope.Obj.Items[0].Email != mainEmail {
				t.Fatalf("expected only main panel client in attachCandidates, got %+v", candEnvelope.Obj)
			}

			// Freeze allMatching selection and attach to forbidden inbound (owner's new inbound).
			freezeResp, err := ownerClient.Get(srv.URL + trimmed + "/panel/api/clients/attachCandidates?inboundIds=" + strconv.Itoa(forbidden.Id) + "&freeze=true")
			if err != nil {
				t.Fatalf("GET attachCandidates freeze: %v", err)
			}
			var freezeEnv struct {
				Success bool `json:"success"`
				Obj     struct {
					Eligible   int64  `json:"eligible"`
					ScopeToken string `json:"scopeToken"`
				} `json:"obj"`
			}
			if err := json.NewDecoder(freezeResp.Body).Decode(&freezeEnv); err != nil {
				freezeResp.Body.Close()
				t.Fatalf("decode freeze response: %v", err)
			}
			freezeResp.Body.Close()
			if !freezeEnv.Success || freezeEnv.Obj.Eligible != 1 || freezeEnv.Obj.ScopeToken == "" {
				t.Fatalf("unexpected freeze response: %+v", freezeEnv)
			}
			jobStatus, jobBody := postJSON(t, ownerClient, srv.URL+trimmed+"/panel/api/clients/bulkAttach", ownerPanelCSRF, map[string]any{
				"inboundIds": []int{forbidden.Id},
				"selection": map[string]any{
					"mode":       "allMatching",
					"scopeToken": freezeEnv.Obj.ScopeToken,
				},
			}, nil)
			if jobStatus != http.StatusOK || jobBody["success"] != true {
				t.Fatalf("bulkAttach allMatching failed: status=%d body=%+v", jobStatus, jobBody)
			}
			jobID := jobBody["obj"].(map[string]any)["jobId"].(string)
			var attachedDone bool
			for i := 0; i < 40; i++ {
				time.Sleep(50 * time.Millisecond)
				sResp, err := ownerClient.Get(srv.URL + trimmed + "/panel/api/clients/bulkAttach/" + jobID)
				if err != nil {
					t.Fatalf("poll bulkAttach: %v", err)
				}
				var sEnv struct {
					Success bool `json:"success"`
					Obj     struct {
						Running bool   `json:"running"`
						Error   string `json:"error"`
						Result  struct {
							Attached int `json:"attached"`
						} `json:"result"`
					} `json:"obj"`
				}
				if err := json.NewDecoder(sResp.Body).Decode(&sEnv); err != nil {
					sResp.Body.Close()
					t.Fatalf("decode bulkAttach status: %v", err)
				}
				sResp.Body.Close()
				if !sEnv.Obj.Running {
					if sEnv.Obj.Error != "" || sEnv.Obj.Result.Attached != 1 {
						t.Fatalf("expected exactly 1 main-panel client attached, got %+v", sEnv.Obj)
					}
					attachedDone = true
					break
				}
			}
			if !attachedDone {
				t.Fatal("bulkAttach job did not finish in time")
			}
			var resellerAttachedToNew int64
			if err := db.Model(&model.ClientInbound{}).Where("client_id = ? AND inbound_id = ?", rec.Id, forbidden.Id).Count(&resellerAttachedToNew).Error; err != nil {
				t.Fatalf("check reseller client inbound count: %v", err)
			}
			if resellerAttachedToNew != 0 {
				t.Fatalf("reseller client %q was unexpectedly attached to main-panel inbound %d", subsetEmail, forbidden.Id)
			}

			// Explicit selection containing a reseller client ID must be rejected.
			badJobStatus, badJobBody := postJSON(t, ownerClient, srv.URL+trimmed+"/panel/api/clients/bulkAttach", ownerPanelCSRF, map[string]any{
				"inboundIds": []int{forbidden.Id},
				"selection": map[string]any{
					"mode":      "explicit",
					"clientIds": []int{rec.Id},
				},
			}, nil)
			if badJobStatus != http.StatusOK || badJobBody["success"] != true {
				t.Fatalf("explicit bulkAttach job start failed: status=%d body=%+v", badJobStatus, badJobBody)
			}
			badJobID := badJobBody["obj"].(map[string]any)["jobId"].(string)
			var rejected bool
			for i := 0; i < 40; i++ {
				time.Sleep(50 * time.Millisecond)
				sResp, err := ownerClient.Get(srv.URL + trimmed + "/panel/api/clients/bulkAttach/" + badJobID)
				if err != nil {
					t.Fatalf("poll explicit bulkAttach: %v", err)
				}
				var sEnv struct {
					Obj struct {
						Running bool   `json:"running"`
						Error   string `json:"error"`
					} `json:"obj"`
				}
				_ = json.NewDecoder(sResp.Body).Decode(&sEnv)
				sResp.Body.Close()
				if !sEnv.Obj.Running {
					if sEnv.Obj.Error == "" {
						t.Fatal("expected explicit bulkAttach with reseller client ID to be rejected")
					}
					rejected = true
					break
				}
			}
			if !rejected {
				t.Fatal("explicit bulkAttach job did not finish in time")
			}

			// 10. Toggling a reseller disabled with preserveExpiry=true keeps its exact
			//     expiry timestamp so remaining days continue counting down normally.
			var dealer model.ResellerAdmin
			if err := db.Where("LOWER(TRIM(username)) = LOWER(TRIM(?))", "DealerOne").First(&dealer).Error; err != nil {
				t.Fatalf("load dealer: %v", err)
			}
			origExpiry := time.Now().Add(15 * 24 * time.Hour).UnixMilli()
			if err := db.Model(&model.ResellerAdmin{}).Where("id = ?", dealer.Id).Updates(map[string]any{
				"days":        30,
				"expiry_time": origExpiry,
			}).Error; err != nil {
				t.Fatalf("seed dealer expiry: %v", err)
			}
			toggleStatus, toggleBody := postJSON(t, ownerClient, srv.URL+trimmed+"/panel/api/admins/update", ownerPanelCSRF, map[string]any{
				"id":             dealer.Id,
				"remark":         dealer.Remark,
				"username":       dealer.Username,
				"volumeGB":       dealer.VolumeGB,
				"days":           30,
				"inbounds":       []int{allowed1.Id, allowed2.Id},
				"enable":         false,
				"preserveExpiry": true,
			}, nil)
			if toggleStatus != http.StatusOK || toggleBody["success"] != true {
				t.Fatalf("disable dealer with preserveExpiry failed: status=%d body=%+v", toggleStatus, toggleBody)
			}
			var afterDisable model.ResellerAdmin
			if err := db.Where("id = ?", dealer.Id).First(&afterDisable).Error; err != nil {
				t.Fatalf("reload dealer after disable: %v", err)
			}
			if afterDisable.Enable || afterDisable.ExpiryTime != origExpiry {
				t.Fatalf("expected disabled dealer to keep expiry %d, got enable=%v expiry=%d", origExpiry, afterDisable.Enable, afterDisable.ExpiryTime)
			}
		})
	}
}
