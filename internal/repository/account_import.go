package repository

import (
	"context"
	"errors"
	"strings"
)

// Ignore legacy casing, but never choose between ambiguous rows.
func (r *Repository) ImportTarget(ctx context.Context, email string) (Account, error) {
	var rows []Account
	if err := r.db.WithContext(ctx).Where("LOWER(TRIM(email)) = ?", strings.ToLower(strings.TrimSpace(email))).Limit(2).Find(&rows).Error; err != nil {
		return Account{}, err
	}
	if len(rows) == 0 {
		return Account{}, ErrNotFound
	}
	if len(rows) > 1 {
		return Account{}, errors.New("ambiguous email")
	}
	return rows[0], nil
}

// Never overwrite a record that changed or was disabled while validation ran.
func (r *Repository) StoreImportedAT(ctx context.Context, old, next Account) error {
	db := r.db.WithContext(ctx)
	if old.ID == 0 {
		return db.Create(&next).Error
	}
	result := db.Model(&Account{}).Where("id = ? AND email = ? AND status = ? AND access_token = ?", old.ID, *old.Email, "异常", old.AccessToken).
		Select("access_token", "status", "last_error", "last_refresh_at", "remaining", "reset_after", "account_id", "user_id", "type", "is_codex").Updates(&next)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("account changed")
	}
	return nil
}
