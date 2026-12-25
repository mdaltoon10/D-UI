// Package controller provides HTTP request handlers and controllers for the 3x-ui web management panel.
// It handles routing, authentication, and API endpoints for managing Xray inbounds, settings, and more.
package controller

import (
	"net/http"
	"strings"

	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"github.com/mdaltoon10/D-UI/v3/internal/logger"
	"github.com/mdaltoon10/D-UI/v3/internal/web/service"
	"github.com/mdaltoon10/D-UI/v3/internal/web/locale"
	"github.com/mdaltoon10/D-UI/v3/internal/web/session"

	"github.com/gin-gonic/gin"
)

// BaseController provides common functionality for all controllers, including authentication checks.
type BaseController struct{}

// checkLogin aborts anonymous requests. A browser gets the login page at the URL it asked for,
// so reloading after the login opens that page; a redirect would lose it.
func (a *BaseController) checkLogin(c *gin.Context) {
	if session.IsLogin(c) {
		return
	}
	if isAjax(c) {
		pureJsonMsg(c, http.StatusUnauthorized, false, I18nWeb(c, "pages.login.loginAgain"))
	} else {
		serveDistPage(c, http.StatusUnauthorized, "login.html")
	}
	c.Abort()
}

func (a *BaseController) checkResellerContext(c *gin.Context) {
	if session.HasResellerSession(c) {
		resellerId := session.GetResellerSessionID(c)
		db := database.GetDB()
		if db != nil {
			var admin model.ResellerAdmin
			if err := db.Where("id = ?", resellerId).First(&admin).Error; err == nil {
				settingService := service.SettingService{}
				mainBasePath, _ := settingService.GetBasePath()
				if mainBasePath == "" {
					mainBasePath = "/"
				}
				correctBasePath := "/"
				trimmedMain := strings.Trim(mainBasePath, "/")
				if trimmedMain != "" {
					correctBasePath += trimmedMain + "/"
				}
				correctBasePath += admin.WebPath + "/"
				currentBasePath := c.GetString("base_path")
				if currentBasePath != correctBasePath {
					if isAjax(c) {
						pureJsonMsg(c, http.StatusForbidden, false, "Unauthorized context")
					} else {
						reqPath := c.Request.URL.Path
						suffix := ""
						if idx := strings.Index(reqPath, "/panel"); idx != -1 {
							suffix = reqPath[idx+len("/panel"):]
						}
						c.Redirect(http.StatusTemporaryRedirect, correctBasePath+"panel"+suffix)
					}
					c.Abort()
					return
				}
			}
		}
	} else if session.GetMasterUser(c) != nil {
		currentBasePath := c.GetString("base_path")
		settingService := service.SettingService{}
		mainBasePath, err := settingService.GetBasePath()
		if err != nil || mainBasePath == "" {
			mainBasePath = "/"
		}
		if currentBasePath != mainBasePath {
			db := database.GetDB()
			if db != nil {
				var admin model.ResellerAdmin
				webPath := strings.Trim(currentBasePath, "/")
				parts := strings.Split(webPath, "/")
				webPath = parts[len(parts)-1]
				if err := db.Where("LOWER(web_path) = LOWER(?)", webPath).First(&admin).Error; err == nil {
					c.Set("IMPERSONATE_RESELLER_ID", admin.Id)
					c.Set("IMPERSONATE_RESELLER_USERNAME", admin.Username)
				}
			}
		}
	}
	c.Next()
}

// I18nWeb retrieves an internationalized message for the web interface based on the current locale.
func I18nWeb(c *gin.Context, name string, params ...string) string {
	anyfunc, funcExists := c.Get("I18n")
	if !funcExists {
		logger.Warning("I18n function not exists in gin context!")
		return ""
	}
	i18nFunc, _ := anyfunc.(func(i18nType locale.I18nType, key string, keyParams ...string) string)
	msg := i18nFunc(locale.Web, name, params...)
	return msg
}
