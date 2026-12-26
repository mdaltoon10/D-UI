package session

import (
	"encoding/gob"
	"net/http"
	"strconv"
	"time"

	"github.com/mdaltoon10/D-UI/v3/internal/database"
	"github.com/mdaltoon10/D-UI/v3/internal/database/model"
	"github.com/mdaltoon10/D-UI/v3/internal/logger"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

const (
	loginUserKey      = "LOGIN_USER"
	loginEpochKey     = "LOGIN_EPOCH"
	apiAuthUserKey    = "api_auth_user"
	sessionCookieName = "d-ui"
)


var masterBasePath = "/"

func SetMasterBasePath(path string) {
	masterBasePath = path
}

func getContextKey(c *gin.Context, key string) string {
	if key == loginUserKey || key == loginEpochKey {
		bp := masterBasePath
		if bp == "" || bp == "/" {
			return key
		}
		return key + "_" + bp
	}
	bp := c.GetString("base_path")
	if bp == "" || bp == "/" {
		bp = masterBasePath
	}
	if bp == "" || bp == "/" {
		return key
	}
	return key + "_" + bp
}

const (
	loginResellerKey         = "LOGIN_RESELLER"
	loginResellerUsernameKey = "LOGIN_RESELLER_USERNAME"
)

func GetLoginReseller(c *gin.Context) string {
	if impersonateID, ok := c.Get("IMPERSONATE_RESELLER_ID"); ok {
		if str, ok := impersonateID.(string); ok {
			return str
		}
	}
	s := sessions.Default(c)
	obj := s.Get(getContextKey(c, loginResellerKey))
	if obj == nil {
		return ""
	}
	switch v := obj.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	}
	return ""
}

func GetResellerSessionID(c *gin.Context) string {
	s := sessions.Default(c)
	obj := s.Get(getContextKey(c, loginResellerKey))
	if obj == nil {
		return ""
	}
	switch v := obj.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	}
	return ""
}

func HasResellerSession(c *gin.Context) bool {
	return GetResellerSessionID(c) != ""
}

func IsResellerLogin(c *gin.Context) bool {
	return GetLoginReseller(c) != ""
}

func GetLoginResellerUsername(c *gin.Context) string {
	if id := GetLoginReseller(c); id != "" {
		if db := database.GetDB(); db != nil {
			var admin model.ResellerAdmin
			if err := db.Select("username").Where("id = ?", id).First(&admin).Error; err == nil && admin.Username != "" {
				return admin.Username
			}
		}
	}
	if impersonateUser, ok := c.Get("IMPERSONATE_RESELLER_USERNAME"); ok {
		if str, ok := impersonateUser.(string); ok {
			return str
		}
	}
	s := sessions.Default(c)
	if obj := s.Get(getContextKey(c, loginResellerUsernameKey)); obj != nil {
		if str, ok := obj.(string); ok && str != "" {
			return str
		}
	}
	if obj := s.Get(loginResellerUsernameKey); obj != nil {
		if str, ok := obj.(string); ok && str != "" {
			return str
		}
	}
	return ""
}

func SetLoginReseller(c *gin.Context, id string, username string) error {
	s := sessions.Default(c)
	// Rotate the pre-login CSRF token without disturbing any independent owner session.
	s.Delete(csrfTokenKey)
	s.Set(getContextKey(c, loginResellerKey), id)
	s.Set(getContextKey(c, loginResellerUsernameKey), username)
	return s.Save()
}

func ClearAdminSession(c *gin.Context) error {
	s := sessions.Default(c)
	s.Delete(getContextKey(c, loginUserKey))
	s.Delete(getContextKey(c, loginEpochKey))
	return s.Save()
}

func ClearResellerSession(c *gin.Context) error {
	s := sessions.Default(c)
	s.Delete(getContextKey(c, loginResellerKey))
	s.Delete(getContextKey(c, loginResellerUsernameKey))
	s.Delete(loginResellerKey)
	s.Delete(loginResellerUsernameKey)
	return s.Save()
}

func init() {
	gob.Register(model.User{})
}

func SetLoginUser(c *gin.Context, user *model.User) error {
	if user == nil {
		return nil
	}
	s := sessions.Default(c)
	// Anyone can mint the anonymous session this request carried and plant it in a browser,
	// so nothing in it, the CSRF token above all, outlives the privilege change.
	s.Clear()
	s.Set(getContextKey(c, loginUserKey), user.Id)
	s.Set(getContextKey(c, loginEpochKey), user.LoginEpoch)
	return s.Save()
}

func SetAPIAuthUser(c *gin.Context, user *model.User) {
	if user == nil {
		return
	}
	c.Set(apiAuthUserKey, user)
}

// GetMasterUser returns the authenticated master admin from the session cookie
// regardless of whether the request targets a reseller path.
func GetMasterUser(c *gin.Context) *model.User {
	if v, ok := c.Get(apiAuthUserKey); ok {
		if u, ok2 := v.(*model.User); ok2 {
			return u
		}
	}
	s := sessions.Default(c)
	obj := s.Get(getContextKey(c, loginUserKey))
	if obj == nil {
		return nil
	}
	userID, ok := sessionUserID(obj)
	if !ok {
		return nil
	}
	user, err := getUserByID(userID)
	if err != nil {
		return nil
	}
	if !sessionEpochMatches(s.Get(getContextKey(c, loginEpochKey)), user.LoginEpoch) {
		return nil
	}
	return user
}

func GetLoginUser(c *gin.Context) *model.User {
	if v, ok := c.Get(apiAuthUserKey); ok {
		if u, ok2 := v.(*model.User); ok2 {
			return u
		}
	}
	s := sessions.Default(c)
	if c.GetBool("is_reseller") || IsResellerLogin(c) {
		if GetLoginReseller(c) != "" {
			return &model.User{Id: 1, Username: "reseller"}
		}
		return nil
	}
	obj := s.Get(getContextKey(c, loginUserKey))
	if obj == nil {
		return nil
	}
	userID, ok := sessionUserID(obj)
	if !ok {
		s.Delete(getContextKey(c, loginUserKey))
		s.Delete(getContextKey(c, loginEpochKey))
		if err := s.Save(); err != nil {
			logger.Warning("session: failed to drop stale user payload:", err)
		}
		return nil
	}
	if legacyUserID, ok := legacySessionUserID(obj); ok {
		s.Set(getContextKey(c, loginUserKey), legacyUserID)
		if err := s.Save(); err != nil {
			logger.Warning("session: failed to migrate legacy user payload:", err)
		}
	}
	user, err := getUserByID(userID)
	if err != nil {
		logger.Warning("session: failed to load user:", err)
		s.Delete(getContextKey(c, loginUserKey))
		s.Delete(getContextKey(c, loginEpochKey))
		if saveErr := s.Save(); saveErr != nil {
			logger.Warning("session: failed to drop missing user:", saveErr)
		}
		return nil
	}
	if !sessionEpochMatches(s.Get(getContextKey(c, loginEpochKey)), user.LoginEpoch) {
		s.Delete(getContextKey(c, loginUserKey))
		s.Delete(getContextKey(c, loginEpochKey))
		if saveErr := s.Save(); saveErr != nil {
			logger.Warning("session: failed to drop stale epoch:", saveErr)
		}
		return nil
	}
	return user
}

func sessionEpochMatches(cookieVal any, userEpoch int64) bool {
	var got int64
	switch v := cookieVal.(type) {
	case nil:
	case int64:
		got = v
	case int:
		got = int64(v)
	case int32:
		got = int64(v)
	case float64:
		got = int64(v)
	default:
		return false
	}
	return got == userEpoch
}

func IsLogin(c *gin.Context) bool {
	if HasResellerSession(c) {
		return true
	}
	if c.GetBool("is_reseller") {
		if c.GetString("reseller_web_path") == "portal" {
			return false
		}
		return IsResellerLogin(c) || GetMasterUser(c) != nil
	}
	return GetLoginUser(c) != nil
}

func sessionUserID(obj any) (int, bool) {
	switch v := obj.(type) {
	case int:
		return v, v > 0
	case int64:
		return int(v), v > 0
	case int32:
		return int(v), v > 0
	case float64:
		id := int(v)
		return id, v == float64(id) && id > 0
	case model.User:
		return v.Id, v.Id > 0
	case *model.User:
		if v == nil {
			return 0, false
		}
		return v.Id, v.Id > 0
	default:
		return 0, false
	}
}

func legacySessionUserID(obj any) (int, bool) {
	switch v := obj.(type) {
	case model.User:
		return v.Id, v.Id > 0
	case *model.User:
		if v == nil {
			return 0, false
		}
		return v.Id, v.Id > 0
	default:
		return 0, false
	}
}

func getUserByID(id int) (*model.User, error) {
	db := database.GetDB()
	if db == nil {
		return nil, http.ErrServerClosed
	}
	user := &model.User{}
	if err := db.Model(model.User{}).Where("id = ?", id).First(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func ClearSession(c *gin.Context) error {
	s := sessions.Default(c)
	s.Clear()
	cookiePath := c.GetString("base_path")
	if cookiePath == "" {
		cookiePath = "/"
	}
	secure := c.Request.TLS != nil
	s.Options(sessions.Options{
		Path:     cookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	if err := s.Save(); err != nil {
		return err
	}
	if cookiePath != "/" {
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     sessionCookieName,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
	return nil
}
