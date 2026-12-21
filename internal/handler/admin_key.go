package handler

import (
	"errors"
	"net/http"

	"github.com/basketikun/chatgpt2api/internal/repository"
	"github.com/basketikun/chatgpt2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AuthHandler) registerAdminKeys(router *gin.RouterGroup) {
	router.GET("/auth/check", func(c *gin.Context) {
		who := identity(c)
		c.Header("Cache-Control", "no-store")
		c.JSON(200, gin.H{"ok": true, "service": "chatgpt2api", "version": h.version, "scope": who.Role, "can_manage_keys": who.ID == "admin", "can_import": true})
	})
	keys := router.Group("/auth/admin-keys", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if identity(c).ID != "admin" {
			c.AbortWithStatusJSON(403, gin.H{"detail": "只有主密钥可以管理管理员密钥"})
			return
		}
		c.Next()
	})
	keys.GET("", func(c *gin.Context) {
		items, err := h.service.AdminKeys(c.Request.Context())
		if err != nil {
			writeError(c, 500, errors.New("密钥列表读取失败"))
			return
		}
		c.JSON(200, gin.H{"items": items})
	})
	keys.POST("", func(c *gin.Context) {
		var form struct {
			Name  string `json:"name"`
			Scope string `json:"scope"`
			Days  int    `json:"expires_in_days"`
		}
		if c.ShouldBindJSON(&form) != nil {
			writeError(c, 400, errors.New("密钥参数无效"))
			return
		}
		if form.Scope == "" {
			form.Scope = service.ImportRole
		}
		item, key, err := h.service.CreateAdminKey(c.Request.Context(), form.Name, form.Scope, form.Days)
		if err != nil {
			writeError(c, 400, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"item": item, "key": key})
	})
	keys.POST("/:id", h.changeAdminKey)
	keys.DELETE("/:id", h.changeAdminKey)
}

func (h *AuthHandler) changeAdminKey(c *gin.Context) {
	var form struct {
		Enabled *bool `json:"enabled"`
	}
	if c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&form) != nil || form.Enabled == nil) {
		writeError(c, 400, errors.New("请指定启用状态"))
		return
	}
	err := h.service.ChangeAdminKey(c.Request.Context(), c.Param("id"), form.Enabled)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(c, 404, errors.New("密钥不存在"))
		return
	}
	if err != nil {
		writeError(c, 500, errors.New("密钥更新失败"))
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
