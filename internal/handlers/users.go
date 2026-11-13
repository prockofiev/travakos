package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"travakos/internal/repository"
)

type UserHandler struct {
	users *repository.UserRepository
}

func NewUserHandler(users *repository.UserRepository) *UserHandler {
	return &UserHandler{
		users: users,
	}
}

type RegisterRequest struct {
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	MiddleName string `json:"middle_name"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Password   string `json:"password"`
	Role       int16  `json:"role"`
}

func UserDataIsValid(user *RegisterRequest) bool {
	if user.FirstName != "" && user.LastName != "" && len(user.Phone) == 11 && strings.Contains(user.Email, "@") && user.Password != "" && (user.Role == 1 || user.Role == 2 || user.Role == 3) {
		return true
	}
	return false
}

func (h *UserHandler) RouteUsersHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.GetUsers(w, r)
	case http.MethodPost:
		h.Create(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
	}
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	var newUser RegisterRequest

	err := json.NewDecoder(r.Body).Decode(&newUser)

	if err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	if !(UserDataIsValid(&newUser)) {
		http.Error(w, "Некорректные данные пользователя", http.StatusBadRequest)
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newUser.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Не удалось обработать пароль", http.StatusInternalServerError)
		return
	}

	user := repository.User{
		FirstName:    newUser.FirstName,
		LastName:     newUser.LastName,
		MiddleName:   newUser.MiddleName,
		Phone:        newUser.Phone,
		Email:        newUser.Email,
		HashPassword: string(passwordHash),
		Role:         newUser.Role,
	}

	userID, err := h.users.CreateUser(r.Context(), user)
	if err != nil {
		http.Error(w, "Ошибка создания пользователя", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(map[string]any{
		"user_id": userID,
		"message": "Пользователь успешно создан",
	})
}

func (h *UserHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.users.GetUsers(r.Context())

	if err != nil {
		http.Error(w, "Ошибка получения списка пользователей", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(users)
}
