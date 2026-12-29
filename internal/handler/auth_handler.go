package handler

import (
	"net/http"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/Aduragbemee/core-api/internal/middleware"
	"github.com/Aduragbemee/core-api/internal/service"
	"github.com/Aduragbemee/core-api/internal/validation"
)

type AuthHandler struct {
	svc *service.AuthService
}

func NewAuthHandler(svc *service.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "Email and password are required")
		return
	}

	tokens, err := h.svc.Login(r.Context(), req.Email, req.Password, r.UserAgent(), middleware.ClientIP(r))
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tokens, nil)
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &req); err != nil || req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "refresh_token is required")
		return
	}

	tokens, err := h.svc.Refresh(r.Context(), req.RefreshToken, r.UserAgent(), middleware.ClientIP(r))
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tokens, nil)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = decodeJSON(r, &req)
	_ = h.svc.Logout(r.Context(), req.RefreshToken)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"}, nil)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	user, err := h.svc.GetProfile(r.Context(), claims.UserID)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user, nil)
}

func (h *AuthHandler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if err := h.svc.LogoutAll(r.Context(), claims.UserID); err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "all_sessions_revoked"}, nil)
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil || req.CurrentPassword == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "current_password and new_password are required")
		return
	}
	if err := validation.ValidatePassword(req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	if err := h.svc.ChangePassword(r.Context(), claims.UserID, req.CurrentPassword, req.NewPassword); err != nil {
		handleDomainError(w, err)
		return
	}
	h.svc.Audit(r.Context(), &claims.UserID, claims.Email, "change_password", "user", claims.UserID.String(), middleware.ClientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_updated"}, nil)
}

func (h *AuthHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		FullName string `json:"full_name"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil || !validation.IsValidEmail(req.Email) || req.FullName == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "valid email, full_name, password, and role are required")
		return
	}
	if !validation.IsOneOf(req.Role, domain.RoleAdmin, domain.RoleManager, domain.RoleEditor, domain.RoleFan) {
		writeError(w, http.StatusBadRequest, "invalid_role", "role must be one of: admin, manager, editor, fan")
		return
	}
	if err := validation.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	u, err := h.svc.CreateUser(r.Context(), req.Email, req.Password, req.FullName, req.Role)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		h.svc.Audit(r.Context(), &claims.UserID, claims.Email, "create_user", "user", u.ID.String(), middleware.ClientIP(r), map[string]string{"email": u.Email, "role": u.Role})
	}
	writeJSON(w, http.StatusCreated, u, nil)
}

func (h *AuthHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	users, total, err := h.svc.ListUsers(r.Context(), p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users, domain.NewPageMeta(p, total))
}

func (h *AuthHandler) SetUserActive(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid user UUID")
		return
	}
	var req struct {
		IsActive bool `json:"is_active"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "is_active boolean is required")
		return
	}
	if err := h.svc.SetUserActive(r.Context(), id, req.IsActive); err != nil {
		handleDomainError(w, err)
		return
	}
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		h.svc.Audit(r.Context(), &claims.UserID, claims.Email, "set_user_active", "user", id.String(), middleware.ClientIP(r), req)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "is_active": req.IsActive}, nil)
}

func (h *AuthHandler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	p := parsePageParams(r)
	logs, total, err := h.svc.ListAuditLogs(r.Context(), p)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, logs, domain.NewPageMeta(p, total))
}
