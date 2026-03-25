package dao

import (
	"AIHelper/model"
	"context"
	"database/sql"
	"errors"
)

type UserDAO struct {
	db *sql.DB
}

func NewUserDAO(db *sql.DB) *UserDAO {
	return &UserDAO{db: db}
}

func (d *UserDAO) GetByUsername(ctx context.Context, username string) (model.User, error) {
	const query = `
SELECT id, name, email, username, password, created_at, updated_at, deleted_at
FROM users
WHERE username = ? AND deleted_at IS NULL
LIMIT 1`

	var user model.User
	err := d.db.QueryRowContext(ctx, query, username).Scan(
		&user.ID,
		&user.Name,
		&user.Email,
		&user.Username,
		&user.Password,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.DeletedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.User{}, sql.ErrNoRows
		}
		return model.User{}, err
	}

	return user, nil
}

func (d *UserDAO) CreateUser(ctx context.Context, req model.RegisterRequest, passwordHash string) (int64, error) {
	const query = `
INSERT INTO users (name, email, username, password, created_at, updated_at)
VALUES (?, ?, ?, ?, NOW(), NOW())`

	result, err := d.db.ExecContext(ctx, query, req.Name, req.Email, req.Username, passwordHash)
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, nil
}
