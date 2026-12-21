package repository

import (
	"context"
	"time"
)

// AdminKey stores only the digest of a random, server-issued credential.
type AdminKey struct {
	ID         string     `gorm:"type:varchar(32);primaryKey" json:"id"`
	Name       string     `gorm:"size:100;not null;uniqueIndex" json:"name"`
	Scope      string     `gorm:"size:32;not null" json:"scope"`
	Digest     string     `gorm:"size:64;not null;uniqueIndex" json:"-"`
	Enabled    bool       `gorm:"not null" json:"enabled"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (r *Repository) AdminKeys(ctx context.Context) ([]AdminKey, error) {
	items := []AdminKey{}
	err := r.db.WithContext(ctx).Order("created_at DESC").Find(&items).Error
	return items, err
}

func (r *Repository) CreateAdminKey(ctx context.Context, item AdminKey) error {
	return r.db.WithContext(ctx).Create(&item).Error
}

func (r *Repository) ActiveAdminKey(ctx context.Context, digest string, touch bool) (AdminKey, error) {
	var item AdminKey
	now := time.Now().UTC()
	query := r.db.WithContext(ctx).Model(&AdminKey{}).Where("digest = ? AND enabled = ?", digest, true)
	result := query.Limit(1).Find(&item)
	if result.Error != nil {
		return item, result.Error
	}
	if result.RowsAffected != 1 || (item.ExpiresAt != nil && !now.Before(*item.ExpiresAt)) {
		return item, ErrNotFound
	}
	if touch && (item.LastUsedAt == nil || now.Sub(*item.LastUsedAt) > time.Minute) {
		if err := r.db.WithContext(ctx).Model(&item).Update("last_used_at", now).Error; err != nil {
			return item, err
		}
	}
	return item, nil
}

func (r *Repository) ChangeAdminKey(ctx context.Context, id string, enabled *bool) error {
	db := r.db.WithContext(ctx).Model(&AdminKey{}).Where("id = ?", id)
	if enabled == nil {
		db = db.Delete(&AdminKey{})
	} else {
		db = db.Update("enabled", *enabled)
	}
	if db.Error != nil {
		return db.Error
	}
	if db.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
