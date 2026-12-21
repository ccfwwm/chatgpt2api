package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/mail"
	"strings"

	"github.com/basketikun/chatgpt2api/internal/service"
	"github.com/gin-gonic/gin"
)

func importOnly(c *gin.Context) bool {
	return identity(c).Role == service.ImportRole || c.GetHeader("X-Account-Import") == "at-only"
}

func importEmail(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	if len(value) > 255 {
		return ""
	}
	addr, err := mail.ParseAddress(value)
	if err != nil || addr.Address != value {
		return ""
	}
	return value
}

func (h *AccountHandler) importStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	email := importEmail(c.Query("query"))
	if email == "" {
		c.JSON(400, gin.H{"code": "missing_email"})
		return
	}
	status, effective, err := h.service.ImportStatus(c.Request.Context(), email)
	if err != nil {
		c.JSON(409, gin.H{"code": "remote_lookup_failed"})
		return
	}
	items := []gin.H{}
	if status != "" {
		items = append(items, gin.H{"email": email, "status": status, "effective_status": effective})
	}
	c.JSON(200, gin.H{"items": items, "total": len(items)})
}

func (h *AccountHandler) importOne(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var body []struct {
		Email string `json:"email"`
		Token string `json:"access_token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || len(body) != 1 || importEmail(body[0].Email) == "" || body[0].Token == "" {
		c.JSON(400, gin.H{"code": "invalid_payload"})
		return
	}
	code := h.service.ImportAT(c.Request.Context(), importEmail(body[0].Email), body[0].Token)
	status := 200
	switch code {
	case "added", "replaced", "remote_disabled", "already_valid":
	case "at_invalid", "email_mismatch":
		status = 422
	case "verification_failed":
		status = 502
	default:
		status = 409
	}
	c.JSON(status, gin.H{"code": code, "ok": status == 200})
}
