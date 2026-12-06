package handlers

import (
	"encoding/json"
	"net/http"
	"travakos/internal/auth"
	"travakos/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	users *repository.UserRepository
	jwt   *auth.Service
}

func NewAuthHandler(users *repository.UserRepository, jwt *auth.Service) *AuthHandler {
	return &AuthHandler{
		users: users,
		jwt:   jwt,
	}
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	if req.Role != 1 && req.Role != 2 {
		http.Error(w, "Для регистрации доступна только роль клиента или мастера", http.StatusBadRequest)
		return
	}

	if !UserDataIsValid(&req) {
		http.Error(w, "Некорректные данные пользователя", http.StatusBadRequest)
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Ошибка обработки пароля", http.StatusInternalServerError)
		return
	}

	user := repository.User{
		FirstName:    req.FirstName,
		LastName:     req.LastName,
		MiddleName:   req.MiddleName,
		Phone:        req.Phone,
		Email:        req.Email,
		HashPassword: string(passwordHash),
		Role:         req.Role,
	}

	userID, err := h.users.CreateUser(r.Context(), user)

	if err != nil {
		http.Error(w, "Ошибка создания пользователя (возможно email или телефон уже заняты)", http.StatusConflict)
		return
	}

	access, refresh, err := h.jwt.GenerateTokens(userID, req.Role)

	if err != nil {
		http.Error(w, "Ошибка создания токена", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{
		"user_id":       userID,
		"access_token":  access,
		"refresh_token": refresh,
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	user, err := h.users.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		http.Error(w, "Неверный email или пароль", http.StatusUnauthorized)
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.HashPassword), []byte(req.Password))
	if err != nil {
		http.Error(w, "Неверный email или пароль", http.StatusUnauthorized)
		return
	}

	access, refresh, err := h.jwt.GenerateTokens(user.UserID, user.Role)
	if err != nil {
		http.Error(w, "Ошибка генерации токенов", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"role":          user.Role,
	})
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken == "" {
		http.Error(w, "Не передан refresh_token", http.StatusBadRequest)
		return
	}

	claims, err := h.jwt.ParseToken(req.RefreshToken)
	if err != nil {
		http.Error(w, "Невалидный или просроченный refresh_token", http.StatusUnauthorized)
		return
	}

	access, refresh, err := h.jwt.GenerateTokens(claims.UserID, claims.Role)
	if err != nil {
		http.Error(w, "Ошибка генерации токенов", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Выход выполнен успешно"))
}
