package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"travakos/internal/middleware"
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
	w.WriteHeader(http.StatusOK)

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
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(users)
}

func (h *UserHandler) GetUserByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		http.Error(w, "ID должен быть положительным числом", http.StatusBadRequest)
		return
	}

	if !canAccessUser(r, id) {
		http.Error(w, "Недостаточно прав для доступа к пользователю", http.StatusForbidden)
		return
	}

	user, err := h.users.GetUserByID(r.Context(), id)

	if err != nil {
		http.Error(w, "Ошибка получения пользователя", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(user)
}

func (h *UserHandler) DeleteUserByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		http.Error(w, "ID должен быть положительным числом", http.StatusBadRequest)
		return
	}

	if !canAccessUser(r, id) {
		http.Error(w, "Недостаточно прав для удаления пользователя", http.StatusForbidden)
		return
	}

	err = h.users.DeleteUserByID(r.Context(), id)

	if err != nil {
		http.Error(w, "Не удалось удалить пользователя", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	w.Write([]byte("Пользователь успешно удалён"))
}

func (h *UserHandler) PatchUserByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		http.Error(w, "ID должен быть положительным числом", http.StatusBadRequest)
		return
	}

	if !canAccessUser(r, id) {
		http.Error(w, "Недостаточно прав для изменения пользователя", http.StatusForbidden)
		return
	}

	var input repository.UpdateUserInput

	err = json.NewDecoder(r.Body).Decode(&input)
	if err != nil {
		http.Error(w, "Некорректные данные пользователя", http.StatusBadRequest)
		return
	}

	role, _ := r.Context().Value(middleware.RoleKey).(int16)
	if input.Role != nil && role != 3 {
		http.Error(w, "Изменять роль может только администратор", http.StatusForbidden)
		return
	}

	err = h.users.PatchUserByID(r.Context(), id, input)

	if err != nil {
		http.Error(w, "Не удалось обновить данные пользователя", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	w.Write([]byte("Данные пользователя обновлены"))
}

func canAccessUser(r *http.Request, targetID int) bool {
	userID, userIDExists := r.Context().Value(middleware.UserIDKey).(int64)
	role, roleExists := r.Context().Value(middleware.RoleKey).(int16)
	return userIDExists && roleExists && (userID == int64(targetID) || role == 3)
}
