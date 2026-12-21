package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/basketikun/chatgpt2api/internal/repository"
)

func (s *AccountService) ImportStatus(ctx context.Context, email string) (string, string, error) {
	item, err := s.repo.ImportTarget(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	effective, _ := item.EffectiveStatus(s.DailyLimit(), time.Now().UTC())
	return item.Status, effective, nil
}

// ImportAT deliberately avoids the general add/refresh path that can acquire an RT.
func (s *AccountService) ImportAT(ctx context.Context, email, token string) string {
	item := repository.Account{AccessToken: token, Status: "正常"}
	if err := applyTokenClaims(&item); err != nil || tokenExpiresWithin(token, 0) {
		return "at_invalid"
	}
	if !strings.EqualFold(strings.TrimSpace(*item.Email), email) {
		return "email_mismatch"
	}
	item.Email = &email
	mu := s.emailLock(email)
	mu.Lock()
	defer mu.Unlock()
	current, err := s.repo.ImportTarget(ctx, email)
	action := "added"
	if err == nil {
		switch current.Status {
		case "禁用":
			return "remote_disabled"
		case "正常", "限流":
			return "already_valid"
		case "异常":
			action = "replaced"
		default:
			return "remote_lookup_failed"
		}
		item.Proxy = current.Proxy
	} else if !errors.Is(err, repository.ErrNotFound) {
		return "remote_lookup_failed"
	}
	probe, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	remaining, reset, err := s.newBackendAPI(item, token).QuotaInfo(probe)
	if err != nil {
		if invalidTokenError(err) {
			return "at_invalid"
		}
		return "verification_failed"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	item.CreatedAt = now
	item.LastRefreshAt = &now
	item.Remaining = remaining
	if reset != "" {
		item.ResetAfter = &reset
	}
	if err := s.repo.StoreImportedAT(ctx, current, item); err != nil {
		return "write_conflict"
	}
	return action
}
