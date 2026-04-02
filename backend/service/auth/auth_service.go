package auth

import (
	"AIHelper/config"
	"AIHelper/dao"
	"AIHelper/model"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserExists         = errors.New("user already exists")
	ErrInvalidRegister    = errors.New("invalid register params")
	ErrInvalidToken       = errors.New("invalid token")
	ErrInternal           = errors.New("internal error")
)

type Service struct {
	userDAO *dao.UserDAO
	redis   *redis.Client
	cfg     config.AuthConfig
}

type refreshSession struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
}

type claims struct {
	UserID   int64  `json:"uid"`
	Username string `json:"username"`
	TokenUse string `json:"token_use"`
	jwt.RegisteredClaims
}

func NewService(userDAO *dao.UserDAO, redisClient *redis.Client, cfg config.AuthConfig) *Service {
	return &Service{
		userDAO: userDAO,
		redis:   redisClient,
		cfg:     cfg,
	}
}

func (s *Service) Login(ctx context.Context, req model.LoginRequest) (model.TokenResponse, error) {
	username := strings.TrimSpace(req.Username)
	password := strings.TrimSpace(req.Password)
	if username == "" || password == "" {
		return model.TokenResponse{}, ErrInvalidCredentials
	}

	user, err := s.userDAO.GetByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.TokenResponse{}, ErrInvalidCredentials
		}
		log.Printf("login query user failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return model.TokenResponse{}, ErrInvalidCredentials
	}

	return s.issueTokens(ctx, user)
}

func (s *Service) Register(ctx context.Context, req model.RegisterRequest) (model.TokenResponse, error) {
	req.Username = strings.TrimSpace(req.Username)
	req.Password = strings.TrimSpace(req.Password)
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(req.Email)

	if req.Username == "" || req.Password == "" {
		return model.TokenResponse{}, ErrInvalidRegister
	}
	if len(req.Password) < 6 {
		return model.TokenResponse{}, ErrInvalidRegister
	}
	if req.Email != "" {
		if _, err := mail.ParseAddress(req.Email); err != nil {
			return model.TokenResponse{}, ErrInvalidRegister
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("register hash password failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	userID, err := s.userDAO.CreateUser(ctx, req, string(hash))
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			return model.TokenResponse{}, ErrUserExists
		}
		log.Printf("register create user failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	user := model.User{
		ID:       userID,
		Username: req.Username,
		Name:     req.Name,
		Email:    req.Email,
	}
	return s.issueTokens(ctx, user)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (model.TokenResponse, error) {
	token := strings.TrimSpace(refreshToken)
	if token == "" {
		return model.TokenResponse{}, ErrInvalidToken
	}

	parsed, err := s.parseToken(token, "refresh")
	if err != nil {
		return model.TokenResponse{}, ErrInvalidToken
	}

	rawSession, err := s.redis.Get(ctx, s.refreshKey(token)).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return model.TokenResponse{}, ErrInvalidToken
		}
		log.Printf("refresh read redis failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	var session refreshSession
	if err := json.Unmarshal([]byte(rawSession), &session); err != nil {
		log.Printf("refresh unmarshal session failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	user := model.User{
		ID:       parsed.UserID,
		Username: parsed.Username,
		Name:     session.Name,
		Email:    session.Email,
	}
	if session.UserID != 0 {
		user.ID = session.UserID
	}

	// Rotate refresh token.
	if err := s.redis.Del(ctx, s.refreshKey(token)).Err(); err != nil {
		log.Printf("refresh delete old token failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	return s.issueTokens(ctx, user)
}

// ParseAccessToken 解析并校验 access token，返回用户基础身份信息。
func (s *Service) ParseAccessToken(tokenString string) (int64, string, error) {
	token := strings.TrimSpace(tokenString)
	if token == "" {
		return 0, "", ErrInvalidToken
	}

	parsed, err := s.parseToken(token, "access")
	if err != nil {
		return 0, "", ErrInvalidToken
	}
	return parsed.UserID, parsed.Username, nil
}

func (s *Service) issueTokens(ctx context.Context, user model.User) (model.TokenResponse, error) {
	now := time.Now()
	accessExpiresAt := now.Add(s.cfg.AccessTTL)
	refreshExpiresAt := now.Add(s.cfg.RefreshTTL)

	accessClaims := claims{
		UserID:   user.ID,
		Username: user.Username,
		TokenUse: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprintf("%d", user.ID),
			ExpiresAt: jwt.NewNumericDate(accessExpiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}

	refreshClaims := claims{
		UserID:   user.ID,
		Username: user.Username,
		TokenUse: "refresh",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprintf("%d", user.ID),
			ExpiresAt: jwt.NewNumericDate(refreshExpiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}

	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims).SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		log.Printf("sign access token failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	refreshToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		log.Printf("sign refresh token failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	session := refreshSession{
		UserID:   user.ID,
		Username: user.Username,
		Name:     user.Name,
		Email:    user.Email,
	}
	payload, err := json.Marshal(session)
	if err != nil {
		log.Printf("marshal refresh session failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	if err := s.redis.Set(ctx, s.refreshKey(refreshToken), payload, s.cfg.RefreshTTL).Err(); err != nil {
		log.Printf("write refresh token redis failed: %v", err)
		return model.TokenResponse{}, ErrInternal
	}

	return model.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.cfg.AccessTTL.Seconds()),
		User: model.UserProfile{
			ID:       user.ID,
			Name:     user.Name,
			Email:    user.Email,
			Username: user.Username,
		},
	}, nil
}

func (s *Service) parseToken(tokenString string, expectedUse string) (claims, error) {
	parsedToken, err := jwt.ParseWithClaims(tokenString, &claims{}, func(token *jwt.Token) (interface{}, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil {
		return claims{}, err
	}

	c, ok := parsedToken.Claims.(*claims)
	if !ok || !parsedToken.Valid {
		return claims{}, ErrInvalidToken
	}
	if c.TokenUse != expectedUse {
		return claims{}, ErrInvalidToken
	}
	return *c, nil
}

func (s *Service) refreshKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "refresh_token:" + hex.EncodeToString(sum[:])
}
