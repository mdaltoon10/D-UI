package controller

import (
	"net/http"
	"strings"

	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"github.com/mdaltoon10/D-UI/v3/internal/util/wirecodec"
	"github.com/mdaltoon10/D-UI/v3/internal/util/wirecodec/nodepb"
	"github.com/mdaltoon10/D-UI/v3/internal/web/mcp"
	"github.com/mdaltoon10/D-UI/v3/internal/web/middleware"
	"github.com/mdaltoon10/D-UI/v3/internal/web/runtime"
	"github.com/mdaltoon10/D-UI/v3/internal/web/service"
	"github.com/mdaltoon10/D-UI/v3/internal/web/service/panel"
	"github.com/mdaltoon10/D-UI/v3/internal/web/service/tgbot"
	"github.com/mdaltoon10/D-UI/v3/internal/web/session"

	"github.com/gin-gonic/gin"
)

// APIController handles the main API routes for the 3x-ui panel, including inbounds and server management.
type APIController struct {
	BaseController
	inboundController     *InboundController
	serverController      *ServerController
	nodeController        *NodeController
	hostController        *HostController
	settingController     *SettingController
	xraySettingController *XraySettingController
	userService           panel.UserService
	settingService        service.SettingService
	apiTokenService       panel.ApiTokenService
	Tgbot                 tgbot.Tgbot
}

// NewAPIController creates a new APIController instance and initializes its routes.
// router is the full engine; MCP tool calls re-enter it as ordinary API requests.
func NewAPIController(g *gin.RouterGroup, router http.Handler) *APIController {
	a := &APIController{}
	a.initRouter(g, router)
	return a
}

func (a *APIController) LastStatus() *service.Status {
	return a.serverController.serverService.LastStatus()
}

// requireMCPEnabled hides the MCP endpoint until the operator turns it on: it hands
// a token's whole API reach to whatever agent holds that token.
func (a *APIController) requireMCPEnabled(c *gin.Context) {
	if enabled, err := a.settingService.GetMcpEnable(); err != nil || !enabled {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Next()
}

func (a *APIController) checkAPIAuth(c *gin.Context) {
	setAuthenticated := func(scope string) {
		if u, err := a.userService.GetFirstUser(); err == nil {
			session.SetAPIAuthUser(c, u)
		}
		c.Set("api_authed", true)
		c.Set("api_token_scope", scope)
	}
	matchedScope := ""
	if after, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok {
		if row, matched := a.apiTokenService.MatchToken(after); matched {
			matchedScope = row.Scope
			if isMovePeerScope(row.Scope) && strings.Contains(c.FullPath(), runtime.InboundMovePeerPath+"/") {
				c.Set(inboundMoveCredentialKey, moveBearerFingerprint(after))
			}
		}
	}
	// Verified mTLS keeps its historical node-sync identity. Only an explicit
	// node-admin bearer elevates it to panel-administration authority.
	if c.Request.TLS != nil && len(c.Request.TLS.VerifiedChains) > 0 {
		scope := model.ApiScopeNodeSync
		if matchedScope == model.ApiScopeNodeAdmin {
			scope = model.ApiScopeNodeAdmin
		}
		setAuthenticated(scope)
		c.Next()
		return
	}
	if matchedScope != "" {
		setAuthenticated(matchedScope)
		c.Next()
		return
	}
	if !session.IsLogin(c) {
		// A presented Bearer token is not an anonymous scan: return 401 so
		// callers can distinguish a bad/disabled token from a wrong base path
		// (NoRoute still 404s). XHR keeps 401; bare unauthenticated stays 404.
		authHdr := c.GetHeader("Authorization")
		if strings.HasPrefix(authHdr, "Bearer ") || c.GetHeader("X-Requested-With") == "XMLHttpRequest" {
			c.AbortWithStatus(http.StatusUnauthorized)
		} else {
			c.AbortWithStatus(http.StatusNotFound)
		}
		return
	}
	if !session.HasResellerSession(c) && c.GetBool("is_reseller") && session.GetMasterUser(c) != nil {
		if wp := c.GetString("reseller_web_path"); wp != "" && wp != "portal" {
			var admin model.ResellerAdmin
			if err := database.GetDB().Where("LOWER(web_path) = LOWER(?)", wp).First(&admin).Error; err == nil {
				c.Set("IMPERSONATE_RESELLER_ID", admin.Id)
				c.Set("IMPERSONATE_RESELLER_USERNAME", admin.Username)
			}
		}
	}
	if session.IsResellerLogin(c) {
		resellerId := session.GetLoginReseller(c)
		var admin model.ResellerAdmin
		if err := database.GetDB().Where("id = ? AND enable = ?", resellerId, true).First(&admin).Error; err != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "msg": "Reseller account is disabled or not found"})
			return
		}
		path := c.Request.URL.Path
		isAllowed := strings.Contains(path, "/panel/api/clients/") ||
			strings.HasSuffix(path, "/panel/api/inbounds/list") ||
			strings.HasSuffix(path, "/panel/api/inbounds/list/slim") ||
			strings.HasSuffix(path, "/panel/api/inbounds/options") ||
			strings.HasSuffix(path, "/panel/api/setting/defaultSettings") ||
			strings.HasSuffix(path, "/panel/api/setting/all") ||
			strings.HasSuffix(path, "/panel/api/server/status") ||
			strings.HasSuffix(path, "/panel/api/server/getPanelUpdateInfo") ||
			strings.HasSuffix(path, "/panel/api/server/getUpdateStatus") ||
			strings.HasSuffix(path, "/panel/api/server/xrayMetricsState") ||
			strings.HasSuffix(path, "/panel/api/server/xrayObservatory") ||
			strings.Contains(path, "/panel/api/server/xrayMetricsHistory/") ||
			strings.Contains(path, "/panel/api/server/xrayObservatoryHistory/") ||
			strings.Contains(path, "/panel/api/server/history/") ||
			strings.Contains(path, "/panel/api/server/overviewHistory/") ||
			strings.Contains(path, "/panel/api/server/cpuHistory/") ||
			strings.Contains(path, "/panel/api/server/xraylogs/") ||
			strings.Contains(path, "/panel/api/server/logs/") ||
			strings.HasSuffix(path, "/panel/api/server/getXrayVersion") ||
			strings.HasSuffix(path, "/panel/api/admins/list") ||
			strings.HasSuffix(path, "/panel/api/admins/resetTraffic") ||
			strings.HasSuffix(path, "/panel/api/admins/self") ||
			strings.HasSuffix(path, "/panel/api/admins/selfUpdate")
		if !isAllowed {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "msg": "Reseller not authorized for this action"})
			return
		}
	}
	c.Next()
}

// monitorScopeAllow exposes only status/metrics routes without sensitive data.
// Keys are route patterns relative to /panel/api.
var monitorScopeAllow = map[string]struct{}{
	"/server/status":                              {},
	"/server/cpuHistory/:bucket":                  {},
	"/server/history/:metric/:bucket":             {},
	"/server/overviewHistory/:bucket":             {},
	"/server/xrayMetricsState":                    {},
	"/server/xrayMetricsHistory/:metric/:bucket":  {},
	"/server/xrayObservatory":                     {},
	"/server/xrayObservatoryHistory/:tag/:bucket": {},
	"/server/getXrayVersion":                      {},
	"/server/getPanelUpdateInfo":                  {},
	"/nodes/history/:id/:metric/:bucket":          {},
}

// nodeSyncScopeAllow is the node-sync route/method allowlist relative to
// /panel/api; Gin patterns prevent concrete parameters broadening authority.
var nodeSyncScopeAllow = map[string]map[string]struct{}{
	"/server/status":               {http.MethodGet: {}},
	"/inbounds/list":               {http.MethodGet: {}},
	"/inbounds/catalog":            {http.MethodGet: {}},
	"/inbounds/trafficSnapshot":    {http.MethodGet: {}},
	"/inbounds/add":                {http.MethodPost: {}},
	"/inbounds/del/:id":            {http.MethodPost: {}},
	"/inbounds/update/:id":         {http.MethodPost: {}},
	"/inbounds/:id/guardedRemark":  {http.MethodPost: {}},
	"/inbounds/:id/subSortIndex":   {http.MethodPost: {}},
	"/clients/add":                 {http.MethodPost: {}},
	"/clients/del/:email":          {http.MethodPost: {}},
	"/clients/del":                 {http.MethodPost: {}, http.MethodDelete: {}},
	"/clients/retireReplica":       {http.MethodPost: {}},
	"/clients/:email/detach":       {http.MethodPost: {}},
	"/clients/update/:email":       {http.MethodPost: {}},
	"/clients/update":              {http.MethodPost: {}},
	"/server/dropDepletedSessions": {http.MethodPost: {}},
	"/server/restartXrayService":   {http.MethodPost: {}},
	"/server/getWebCertFiles":      {http.MethodGet: {}},
	"/server/descendants":          {http.MethodGet: {}},
	"/clients/resetTraffic/:email": {http.MethodPost: {}},
	"/clients/bulkResetTraffic":    {http.MethodPost: {}},
	"/inbounds/resetAllTraffics":   {http.MethodPost: {}},
	"/inbounds/:id/resetTraffic":   {http.MethodPost: {}},
	"/clients/onlinesByGuid":       {http.MethodPost: {}},
	"/clients/onlines":             {http.MethodPost: {}},
	"/clients/lastOnline":          {http.MethodPost: {}},
	"/clients/activeInbounds":      {http.MethodPost: {}},
	"/inbounds/pushClientTraffics": {http.MethodPost: {}},
	"/server/clientIps":            {http.MethodGet: {}, http.MethodPost: {}},
	"/clients/clientIpsByGuid":     {http.MethodPost: {}},
	"/hosts/list":                  {http.MethodGet: {}},
}

var nodeAdminScopeAllow = map[string]map[string]struct{}{
	"/inbounds/summary":     {http.MethodGet: {}},
	"/server/updatePanel":   {http.MethodPost: {}},
	"/setting/restartPanel": {http.MethodPost: {}},
	"/xray/masterRouting":   {http.MethodPost: {}},
}

func scopeAllows(allow map[string]map[string]struct{}, path, method string) bool {
	methods, exists := allow[path]
	if !exists {
		return false
	}
	_, exists = methods[method]
	return exists
}

// enforceTokenScope applies explicit allowlists to restricted API tokens.
// Admin tokens and session-login users retain their existing behavior.
func (a *APIController) enforceTokenScope(c *gin.Context) {
	scopeVal, ok := c.Get("api_token_scope")
	if !ok {
		c.Next()
		return
	}
	scope, _ := scopeVal.(string)
	if scope == model.ApiScopeAdmin {
		c.Next()
		return
	}
	deny := func() {
		if wantsProtobufResponse(c) {
			writeProtoEnvelope(c, http.StatusForbidden, &nodepb.Envelope{
				Success: false,
				Msg:     "this API token is not permitted to access this endpoint",
			})
			c.Abort()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"success": false,
			"msg":     "this API token is not permitted to access this endpoint",
		})
	}
	rel := relAPIPath(c.FullPath())
	bindingProbe := rel == "/clients/get" && c.Request.Method == http.MethodGet &&
		c.Request.URL.Query().Has("deleteBinding") && c.GetHeader(wirecodec.MasterPushHeader) == "1"
	switch scope {
	case model.ApiScopeMonitor:
		if _, allowed := monitorScopeAllow[rel]; allowed && (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
			c.Next()
			return
		}
	case model.ApiScopeNodeSync:
		if bindingProbe || scopeAllows(nodeSyncScopeAllow, rel, c.Request.Method) {
			c.Next()
			return
		}
	case model.ApiScopeNodeAdmin:
		if bindingProbe || scopeAllows(nodeSyncScopeAllow, rel, c.Request.Method) || scopeAllows(nodeAdminScopeAllow, rel, c.Request.Method) {
			c.Next()
			return
		}
	default:
		deny()
		return
	}
	deny()
}

func relAPIPath(fullPath string) string {
	const marker = "/panel/api"
	_, after, ok := strings.Cut(fullPath, marker)
	if !ok {
		return ""
	}
	return after
}

// initRouter sets up the API routes for inbounds, server, and other endpoints.
func (a *APIController) initRouter(g *gin.RouterGroup, router http.Handler) {
	a.registerInboundMovePeerRoutes(g)
	// Main API group
	api := g.Group("/panel/api")
	api.Use(a.checkAPIAuth)
	api.Use(a.enforceTokenScope)
	// Decode + verify the node config envelope (zstd + X-Config-Sha256) and
	// advertise support, before CSRF/handlers read the body.
	api.Use(middleware.ConfigEnvelopeMiddleware())
	api.Use(middleware.CSRFMiddleware(getRemoteIp))

	api.GET("/openapi.json", ServeOpenAPISpec)

	// Inbounds API
	inbounds := api.Group("/inbounds")
	a.inboundController = NewInboundController(inbounds)

	clients := api.Group("/clients")
	NewClientController(clients)
	NewGroupController(clients)

	// Server API
	server := api.Group("/server")
	a.serverController = NewServerController(server)

	// Nodes API — multi-panel management
	nodes := api.Group("/nodes")
	a.nodeController = NewNodeController(nodes)
	a.nodeController.localStatus = a.LastStatus

	// Hosts API — per-inbound override endpoints for subscription links
	hosts := api.Group("/hosts")
	a.hostController = NewHostController(hosts)

	admins := api.Group("/admins")
	NewAdminController(admins, a.inboundController.inboundService)

	// Settings + Xray config management live under the API surface too, so the
	// same API token drives them. Paths are /panel/api/setting/* and
	// /panel/api/xray/*.
	a.settingController = NewSettingController(api)
	a.xraySettingController = NewXraySettingController(api)

	// Subscription balancers — client-side balancers for the JSON sub output
	NewSubBalancerController(api)

	// REALITY watch — spare targets and automatic replacement per REALITY inbound
	NewRealityWatchController(api.Group("/realityWatch"))

	// Extra routes
	api.POST("/backuptotgbot", a.BackuptoTgbot)
	mcpHandler := gin.WrapH(mcp.NewHandler(router))
	api.POST(mcp.Path, a.requireMCPEnabled, mcpHandler)
	// Clients probe GET for an event stream; the handler's 405 is the spec's "none here".
	api.GET(mcp.Path, a.requireMCPEnabled, mcpHandler)
}

// BackuptoTgbot sends a backup of the panel data to Telegram bot admins.
func (a *APIController) BackuptoTgbot(c *gin.Context) {
	a.Tgbot.SendBackupToAdmins()
}
