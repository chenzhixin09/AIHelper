package dao

import (
	"AIHelper/model"
	"context"
	"time"

	"gorm.io/gorm"
)

type UserDAO struct {
	db *gorm.DB
}

func NewUserDAO(db *gorm.DB) *UserDAO {
	return &UserDAO{db: db}
}

func (d *UserDAO) GetByUsername(ctx context.Context, username string) (model.User, error) {
	var user model.User
	err := d.db.WithContext(ctx).
		Table("users").
		Where("username = ? AND deleted_at IS NULL", username).
		First(&user).Error
	if err != nil {
		return model.User{}, err
	}

	return user, nil
}

func (d *UserDAO) CreateUser(ctx context.Context, req model.RegisterRequest, passwordHash string) (int64, error) {
	now := time.Now()
	user := model.User{
		Name:      req.Name,
		Email:     req.Email,
		Username:  req.Username,
		Password:  passwordHash,
		CreatedAt: &now,
		UpdatedAt: &now,
	}
	if err := d.db.WithContext(ctx).Table("users").Create(&user).Error; err != nil {
		return 0, err
	}
	return user.ID, nil
}
