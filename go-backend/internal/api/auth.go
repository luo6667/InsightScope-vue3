package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
)

const currentUserKey = "currentUser"

func publicUser(user data.User) gin.H {
	return gin.H{"id": strconv.FormatUint(user.ID, 10), "username": user.Username,
		"displayName": user.DisplayName, "role": user.Role, "active": user.Active}
}

func (s Server) requireSession(c *gin.Context) {
	if !s.AuthEnabled {
		s.requireToken(c)
		return
	}
	user, raw, err := auth.Authenticate(c.Request.Context(), s.DB, c.Request)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
		if !auth.VerifyCSRF(raw, c.GetHeader("X-CSRF-Token")) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "请求验证失败，请刷新页面重试"})
			return
		}
	}
	c.Set(currentUserKey, user)
	c.Set("sessionRaw", raw)
}

func currentUser(c *gin.Context) (data.User, bool) {
	value, exists := c.Get(currentUserKey)
	if !exists {
		return data.User{}, false
	}
	user, ok := value.(data.User)
	return user, ok
}

func (s Server) requireAdmin(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok || user.Role != "admin" {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "此操作仅管理员可执行"})
	}
}

func sessionCookie(c *gin.Context, raw string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	c.SetCookie(auth.CookieName, raw, maxAge, "/", "", secure, true)
}

func (s Server) login(c *gin.Context) {
	var body struct{ Username, Password string }
	if c.ShouldBindJSON(&body) != nil || len(body.Username) > 64 || len(body.Password) > 72 {
		c.JSON(400, gin.H{"error": "账号或密码不合法"})
		return
	}
	var user data.User
	err := s.DB.WithContext(c).Where("username = ? AND active = ?", strings.TrimSpace(body.Username), true).First(&user).Error
	if err != nil || !auth.CheckPassword(user.PasswordHash, body.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "账号或密码错误"})
		return
	}
	raw, err := auth.CreateSession(c.Request.Context(), s.DB, user.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "登录失败"})
		return
	}
	sessionCookie(c, raw, int(auth.SessionLifetime.Seconds()))
	c.JSON(200, gin.H{"user": publicUser(user), "csrfToken": auth.CSRFToken(raw)})
}

func (s Server) me(c *gin.Context) {
	user, _ := currentUser(c)
	raw, _ := c.Get("sessionRaw")
	c.JSON(200, gin.H{"user": publicUser(user), "csrfToken": auth.CSRFToken(raw.(string))})
}

func (s Server) logout(c *gin.Context) {
	raw, _ := c.Get("sessionRaw")
	if err := auth.RevokeSession(c.Request.Context(), s.DB, raw.(string)); err != nil {
		c.JSON(500, gin.H{"error": "退出失败"})
		return
	}
	if user, ok := currentUser(c); ok && s.DisconnectUser != nil {
		s.DisconnectUser(user.ID)
	}
	sessionCookie(c, "", -1)
	c.Status(204)
}

func (s Server) listUsers(c *gin.Context) {
	var users []data.User
	if err := s.DB.WithContext(c).Order("id ASC").Find(&users).Error; err != nil {
		c.JSON(500, gin.H{"error": "查询账号失败"})
		return
	}
	items := make([]gin.H, 0, len(users))
	for _, user := range users {
		items = append(items, publicUser(user))
	}
	c.JSON(200, gin.H{"users": items})
}

func (s Server) createUser(c *gin.Context) {
	var body struct{ Username, DisplayName, Password, Role string }
	if c.ShouldBindJSON(&body) != nil || !auth.ValidUsername(body.Username) || strings.TrimSpace(body.DisplayName) == "" || len([]rune(body.DisplayName)) > 100 || (body.Role != "admin" && body.Role != "member") {
		c.JSON(400, gin.H{"error": "账号信息不合法"})
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	user := data.User{Username: body.Username, DisplayName: strings.TrimSpace(body.DisplayName), PasswordHash: hash, Role: body.Role, Active: true}
	if err := s.DB.WithContext(c).Create(&user).Error; err != nil {
		c.JSON(409, gin.H{"error": "账号已存在或保存失败"})
		return
	}
	c.JSON(201, gin.H{"user": publicUser(user)})
}

func (s Server) changeUser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("userId"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "账号 ID 不合法"})
		return
	}
	var body struct {
		DisplayName string `json:"displayName"`
		Active      *bool  `json:"active"`
	}
	if c.ShouldBindJSON(&body) != nil || body.Active == nil || strings.TrimSpace(body.DisplayName) == "" || len([]rune(body.DisplayName)) > 100 {
		c.JSON(400, gin.H{"error": "账号信息不合法"})
		return
	}
	actor, _ := currentUser(c)
	if actor.ID == id && !*body.Active {
		c.JSON(400, gin.H{"error": "不能停用自己的账号"})
		return
	}
	var user data.User
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, id).Error; err != nil {
			return err
		}
		user.DisplayName = strings.TrimSpace(body.DisplayName)
		user.Active = *body.Active
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		if !user.Active {
			return tx.Where("userId = ?", id).Delete(&data.UserSession{}).Error
		}
		return nil
	})
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(404, gin.H{"error": "账号不存在"})
		} else {
			c.JSON(500, gin.H{"error": "更新账号失败"})
		}
		return
	}
	if !user.Active && s.DisconnectUser != nil {
		s.DisconnectUser(id)
	}
	c.JSON(200, gin.H{"user": publicUser(user)})
}

func (s Server) sessionStatus(c *gin.Context) {
	if !s.AuthEnabled {
		c.JSON(200, gin.H{"authRequired": s.AccessToken != ""})
		return
	}
	var count int64
	if err := s.DB.WithContext(c).Model(&data.User{}).Count(&count).Error; err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "账号服务暂不可用"})
		return
	}
	status := gin.H{"authRequired": true, "authMode": "account", "setupRequired": count == 0}
	if count > 0 {
		if user, raw, err := auth.Authenticate(c.Request.Context(), s.DB, c.Request); err == nil {
			status["user"] = publicUser(user)
			status["csrfToken"] = auth.CSRFToken(raw)
		}
	}
	c.JSON(200, status)
}
