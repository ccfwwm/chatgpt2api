package handler

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/basketikun/chatgpt2api/internal/config"
	"github.com/basketikun/chatgpt2api/internal/repository"
	"github.com/basketikun/chatgpt2api/internal/service"
	"github.com/gin-gonic/gin"
)

func TestScopedManagement(t *testing.T) {
	engine, repo, auth := setupAuthTestRouter(t)
	NewAuthHandler(auth, "test").RegisterLogin(engine)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/backend-api/conversation/init" {
			t.Error("unexpected upstream request")
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"limits_progress":[{"feature_name":"image_gen","remaining":2}]}`))
	}))
	defer backend.Close()
	accounts := service.NewAccountService(repo, service.NewProxyService(&config.Config{})).WithUpstreamBaseURLs(backend.URL, "")
	NewAccountHandler(accounts).RegisterRoutes(engine.Group("/api", Identity(auth), Admin))
	engine.GET("/v1/models", Identity(auth), func(c *gin.Context) { c.Status(200) })
	check := func(key, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s got %d want %d", method, path, rec.Code, want)
		}
		return rec.Body.String()
	}
	root := "admin-secret"
	path := "/api/auth/admin-keys"
	issue := func(scope string) (string, string) {
		var data struct {
			Key  string
			Item repository.AdminKey
		}
		raw := check(root, "POST", path, `{"name":"`+scope+`","scope":"`+scope+`","expires_in_days":7}`, 201)
		if json.Unmarshal([]byte(raw), &data) != nil || data.Key == "" || data.Item.ID == "" || data.Item.ExpiresAt == nil {
			t.Fatal("bad issue response")
		}
		return data.Key, path + "/" + data.Item.ID
	}
	key, entry := issue(service.ImportRole)
	admin, _ := issue("admin")
	if _, err := auth.Create(t.Context(), "viewer", "user-only", []string{"free"}, []string{"web"}); err != nil {
		t.Fatal(err)
	}
	check("user-only", "POST", path, "{}", 403)
	check(admin, "POST", "/auth/login", "", 200)
	check(admin, "GET", "/api/accounts/summary", "", 200)
	check(admin, "POST", path, "{}", 403)
	check(key, "GET", "/api/auth/check", "", 200)
	check(key, "GET", path, "", 403)
	check(key, "POST", "/auth/login", "", 401)
	check(key, "GET", "/v1/models", "", 403)
	check(key, "DELETE", "/api/accounts", "{}", 403)
	check(key, "POST", "/api/accounts/update", "{}", 403)
	check(key, "GET", "/api/accounts", "", 400)
	list := check(root, "GET", path, "", 200)
	if strings.Contains(list, key) || strings.Contains(list, "digest") || strings.Contains(list, admin) {
		t.Fatal("secret in key list")
	}
	items, err := repo.AdminKeys(t.Context())
	if err != nil || len(items) != 2 || items[0].Digest == admin || items[1].Digest == key {
		t.Fatal("check stored digests")
	}
	const query = "/api/accounts?query=TEST@example.org"
	check(key, "GET", query, "", 200)
	check(key, "POST", "/api/accounts", `[{"email":"test@example.org","access_token":"x","refresh_token":"x"}]`, 400)
	token := func(id string) string {
		return "x." + base64.RawURLEncoding.EncodeToString([]byte(`{"https://api.openai.com/auth":{},"https://api.openai.com/profile":{"email":"test@example.org"}}`)) + "." + id
	}
	post := func(id string, code string) {
		t.Helper()
		raw := check(key, "POST", "/api/accounts", `[{"email":" TEST@example.org ","access_token":"`+token(id)+`"}]`, 200)
		if !strings.Contains(raw, code) {
			t.Fatal("missing result", code)
		}
	}
	check(key, "POST", "/api/accounts", `[{"email":"other@example.org","access_token":"`+token("other")+`"}]`, 422)
	post("first", "added")
	post("again", "already_valid")
	if strings.Contains(check(key, "GET", query, "", 200), "token") {
		t.Fatal("sensitive field in status response")
	}
	ctx := t.Context()
	if _, err := repo.UpdateAccount(ctx, "test@example.org", map[string]any{"status": "禁用"}); err != nil {
		t.Fatal(err)
	}
	post("disabled", "remote_disabled")
	if _, err := repo.UpdateAccount(ctx, "test@example.org", map[string]any{"status": "异常"}); err != nil {
		t.Fatal(err)
	}
	post("new", "replaced")
	account, err := repo.AccountByEmail(ctx, "test@example.org")
	if err != nil || account.Status != "正常" || account.AccessToken != token("new") {
		t.Fatal("replace failed")
	}
	check(root, "POST", entry, `{"enabled":false}`, 200)
	check(key, "GET", query, "", 401)
	check(root, "POST", entry, `{"enabled":true}`, 200)
	check(key, "GET", query, "", 200)
	check(root, "DELETE", entry, "", 200)
	check(key, "GET", query, "", 401)
	past := time.Now().Add(-time.Hour)
	expired := items[0]
	expired.ID = "expired"
	expired.Digest = "expired"
	expired.ExpiresAt = &past
	expired.Name = "expired"
	if err := repo.CreateAdminKey(ctx, expired); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ActiveAdminKey(ctx, "expired", false); err == nil {
		t.Fatal("expired key accepted")
	}
}
