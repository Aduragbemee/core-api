package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Aduragbemee/core-api/internal/auth"
	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/repository"
	"github.com/google/uuid"
)

type AuthTokens struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	TokenType    string       `json:"token_type"`
	ExpiresAt    time.Time    `json:"expires_at"`
	User         *domain.User `json:"user"`
}

type AuthService struct {
	repo   *repository.AuthRepository
	tokens *auth.TokenManager
	logger *slog.Logger
}

func NewAuthService(repo *repository.AuthRepository, tokens *auth.TokenManager, logger *slog.Logger) *AuthService {
	return &AuthService{repo: repo, tokens: tokens, logger: logger}
}

func (s *AuthService) SeedInitialAdmin(ctx context.Context, email, password, fullName string) error {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(password) == "" {
		return nil
	}
	count, err := s.repo.CountAdmins(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	u := &domain.User{
		Email:        strings.ToLower(strings.TrimSpace(email)),
		PasswordHash: hash,
		FullName:     fullName,
		Role:         domain.RoleAdmin,
		IsActive:     true,
	}
	if err := s.repo.CreateUser(ctx, u); err != nil {
		return err
	}
	s.logger.Info("seeded initial admin account", "email", u.Email)
	return nil
}

func (s *AuthService) Login(ctx context.Context, email, password, userAgent, ip string) (*AuthTokens, error) {
	u, err := s.repo.GetUserByEmail(ctx, strings.TrimSpace(email))
	if err != nil || !u.IsActive || !auth.VerifyPassword(u.PasswordHash, password) {
		return nil, domain.ErrUnauthorized
	}

	_ = s.repo.UpdateLastLogin(ctx, u.ID)
	return s.issueTokenPair(ctx, u, uuid.New(), userAgent, ip)
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken, userAgent, ip string) (*AuthTokens, error) {
	hash := auth.HashToken(rawRefreshToken)
	stored, err := s.repo.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	// Token reuse detection: if a previously revoked token is replayed, revoke the entire family!
	if stored.RevokedAt != nil {
		s.logger.Warn("refresh token reuse attack detected; revoking token family",
			"user_id", stored.UserID, "family_id", stored.FamilyID, "ip", ip)
		_ = s.repo.RevokeTokenFamily(ctx, stored.FamilyID)
		return nil, domain.ErrUnauthorized
	}
	if time.Now().UTC().After(stored.ExpiresAt) {
		return nil, domain.ErrUnauthorized
	}

	// Rotate refresh token within the same family
	_ = s.repo.RevokeRefreshToken(ctx, hash)

	u, err := s.repo.GetUserByID(ctx, stored.UserID)
	if err != nil || !u.IsActive {
		return nil, domain.ErrUnauthorized
	}

	return s.issueTokenPair(ctx, u, stored.FamilyID, userAgent, ip)
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil
	}
	return s.repo.RevokeRefreshToken(ctx, auth.HashToken(rawRefreshToken))
}

func (s *AuthService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return s.repo.RevokeAllUserRefreshTokens(ctx, userID)
}

func (s *AuthService) ChangePassword(ctx context.Context, userID uuid.UUID, currentPassword, newPassword string) error {
	u, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !auth.VerifyPassword(u.PasswordHash, currentPassword) {
		return domain.ErrUnauthorized
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.repo.UpdateUserPassword(ctx, userID, hash); err != nil {
		return err
	}
	// Force re-login on all other sessions after password change
	return s.repo.RevokeAllUserRefreshTokens(ctx, userID)
}

func (s *AuthService) CreateUser(ctx context.Context, email, password, fullName, role string) (*domain.User, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	u := &domain.User{
		Email:        strings.ToLower(strings.TrimSpace(email)),
		PasswordHash: hash,
		FullName:     strings.TrimSpace(fullName),
		Role:         role,
		IsActive:     true,
	}
	if err := s.repo.CreateUser(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *AuthService) ListUsers(ctx context.Context, p domain.PageParams) ([]domain.User, int64, error) {
	return s.repo.ListUsers(ctx, p)
}

func (s *AuthService) SetUserActive(ctx context.Context, userID uuid.UUID, active bool) error {
	if err := s.repo.SetUserActive(ctx, userID, active); err != nil {
		return err
	}
	if !active {
		_ = s.repo.RevokeAllUserRefreshTokens(ctx, userID)
	}
	return nil
}

func (s *AuthService) GetProfile(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return s.repo.GetUserByID(ctx, userID)
}

func (s *AuthService) Audit(ctx context.Context, actorID *uuid.UUID, actorEmail, action, resourceType, resourceID, ip string, details any) {
	raw, _ := json.Marshal(details)
	if err := s.repo.RecordAuditLog(ctx, &domain.AuditLog{
		ActorID:      actorID,
		ActorEmail:   actorEmail,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		IPAddress:    ip,
		Details:      raw,
	}); err != nil {
		s.logger.Warn("failed to record audit log", "error", err)
	}
}

func (s *AuthService) ListAuditLogs(ctx context.Context, p domain.PageParams) ([]domain.AuditLog, int64, error) {
	return s.repo.ListAuditLogs(ctx, p)
}

func (s *AuthService) issueTokenPair(ctx context.Context, u *domain.User, familyID uuid.UUID, userAgent, ip string) (*AuthTokens, error) {
	accessToken, exp, err := s.tokens.GenerateAccessToken(u)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}
	rawRefresh, err := auth.GenerateOpaqueToken(32)
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}
	rt := &domain.RefreshToken{
		UserID:    u.ID,
		FamilyID:  familyID,
		TokenHash: auth.HashToken(rawRefresh),
		UserAgent: userAgent,
		IPAddress: ip,
		ExpiresAt: time.Now().UTC().Add(s.tokens.RefreshTTL()),
	}
	if err := s.repo.StoreRefreshToken(ctx, rt); err != nil {
		return nil, err
	}

	return &AuthTokens{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresAt:    exp,
		User:         u,
	}, nil
}
