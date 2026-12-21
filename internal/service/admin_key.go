package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/basketikun/chatgpt2api/internal/repository"
	"github.com/google/uuid"
)

const ImportRole = "accounts:import"
const managedPrefix = "cg2_"

const keySize = 32

func isManagedKey(key string) bool {
	return len(key) == len(managedPrefix)+base64.RawURLEncoding.EncodedLen(keySize) && strings.HasPrefix(key, managedPrefix)
}

func digestKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])
}

func (s *AuthService) AdminKeys(ctx context.Context) ([]repository.AdminKey, error) {
	return s.repo.AdminKeys(ctx)
}

func (s *AuthService) CreateAdminKey(ctx context.Context, name, scope string, days int) (repository.AdminKey, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || (scope != "admin" && scope != ImportRole) || days < 0 || days > 3650 {
		return repository.AdminKey{}, "", errors.New("请填写名称，选择管理或导入权限，并检查有效期")
	}
	now := time.Now().UTC()
	item := repository.AdminKey{ID: strings.ReplaceAll(uuid.NewString(), "-", ""), Name: name, Scope: scope, Enabled: true, CreatedAt: now}
	if days > 0 {
		expires := now.AddDate(0, 0, days)
		item.ExpiresAt = &expires
	}
	b := make([]byte, keySize)
	rand.Read(b)
	key := managedPrefix + base64.RawURLEncoding.EncodeToString(b)
	item.Digest = digestKey(key)
	if err := s.repo.CreateAdminKey(ctx, item); err != nil {
		return repository.AdminKey{}, "", errors.New("创建失败，请检查名称是否重复或数据库是否可用")
	}
	return item, key, nil
}

func (s *AuthService) ChangeAdminKey(ctx context.Context, id string, enabled *bool) error {
	return s.repo.ChangeAdminKey(ctx, id, enabled)
}
