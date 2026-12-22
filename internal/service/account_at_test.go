package service

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/basketikun/chatgpt2api/internal/config"
	"github.com/basketikun/chatgpt2api/internal/repository"
	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
)

type accessTokenProbeStub struct {
	tls_client.HttpClient
	invalid map[string]bool
}

func (s *accessTokenProbeStub) Do(req *fhttp.Request) (*fhttp.Response, error) {
	token := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
	if s.invalid[token] {
		return &fhttp.Response{StatusCode: 401, Header: fhttp.Header{}, Body: io.NopCloser(strings.NewReader(`{"detail":"token expired"}`))}, nil
	}
	return &fhttp.Response{StatusCode: 200, Header: fhttp.Header{}, Body: io.NopCloser(strings.NewReader(`{"accounts":{"default":{"account":{"plan_type":"plus"}}}}`))}, nil
}

func TestTextTokenForModelSkipsInvalidAccessToken(t *testing.T) {
	ctx := context.Background()
	repo, err := repository.Open("sqlite:///" + filepath.Join(t.TempDir(), "at.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	cfg := &config.Config{DefaultModel: "auto", Account: config.AccountSettings{AutoRemoveInvalid: true}}
	proxy := NewProxyService(cfg)
	badEmail, goodEmail := "bad-at@example.test", "good-at@example.test"
	badToken := makeJWT(badEmail, "plus", "client-test", time.Now().Add(48*time.Hour))
	goodToken := makeJWT(goodEmail, "plus", "client-test", time.Now().Add(48*time.Hour))
	_, _, err = repo.SaveAccounts(ctx, []repository.Account{
		{AccessToken: badToken, Email: &badEmail, Type: "plus", Status: "正常", CreatedAt: time.Now().UTC().Format(time.RFC3339)},
		{AccessToken: goodToken, Email: &goodEmail, Type: "plus", Status: "正常", CreatedAt: time.Now().UTC().Format(time.RFC3339)},
	})
	if err != nil {
		t.Fatal(err)
	}
	proxy.tlsClient["|300"] = &accessTokenProbeStub{invalid: map[string]bool{badToken: true}}
	service := NewAccountService(repo, proxy)
	got, err := service.TextTokenForModel(ctx, nil, map[string]bool{"plus": true}, "auto")
	if err != nil || got != goodToken {
		t.Fatalf("expected failover to healthy AT, got token=%q err=%v", got, err)
	}
	bad, err := repo.AccountByEmail(ctx, badEmail)
	if err != nil {
		t.Fatal(err)
	}
	if bad.Status != "异常" {
		t.Fatalf("invalid AT account status=%q, want 异常", bad.Status)
	}
}

func TestInvalidAccessTokenWithoutRefreshTokenIsKept(t *testing.T) {
	ctx := context.Background()
	repo, err := repository.Open("sqlite:///" + filepath.Join(t.TempDir(), "keep-at.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	cfg := &config.Config{Account: config.AccountSettings{AutoRemoveInvalid: true}}
	service := NewAccountService(repo, NewProxyService(cfg))
	email := "keep-at@example.test"
	token := makeJWT(email, "plus", "client-test", time.Now().Add(48*time.Hour))
	if _, _, err := repo.SaveAccounts(ctx, []repository.Account{{
		AccessToken: token,
		Email:       &email,
		Status:      "正常",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}}); err != nil {
		t.Fatal(err)
	}

	service.MarkInvalidIfTokenMatches(ctx, 1, token, "access_token 已失效")
	item, err := repo.AccountByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != "异常" {
		t.Fatalf("invalid AT status=%q, want 异常", item.Status)
	}
}
