package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"travakos/internal/database"

	"github.com/joho/godotenv"
)

type User struct {
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	MiddleName string `json:"middle_name"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Password   string `json:"password"`
	Role       int8   `json:"role"`
}

func UserDataIsValid(user *User) bool {
	if user.FirstName != "" && user.LastName != "" && len(user.Phone) == 11 && strings.Contains(user.Email, "@") && user.Password != "" && (user.Role == 1 || user.Role == 2 || user.Role == 3) {
		return true
	}
	return false
}

func main() {
	if err := godotenv.Load(); err != nil {
		fmt.Println("Файл .env не найден, используются системные переменные")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fmt.Println("Не задана переменная DATABASE_URL")
		return
	}

	pool, err := database.Connect(context.Background(), dbURL)

	if err != nil {
		fmt.Println("Ошибка подключения к БД:", err)
		return
	}

	defer pool.Close()

	fmt.Println("Подключение к PostgreSQL успешно!")

	http.HandleFunc("/", home)
	http.HandleFunc("/about", about)
	http.HandleFunc("/user", user)

	err = http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println("При запуске сервера произошла ошибка:", err)
	}
}

func home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {

		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("Добро пожаловать на травакос!"))
			return
		}

		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Другие методы не доступны!", http.StatusMethodNotAllowed)

	} else {
		http.Error(w, "404 Страница не найдена!", http.StatusNotFound)
	}
}

func about(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Сервис по заказу услуг покоса травы."))
		return
	}

	w.Header().Set("Allow", http.MethodGet)
	http.Error(w, "Другие методы не доступны!", http.StatusMethodNotAllowed)
}

func user(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		user := User{}
		err := json.NewDecoder(r.Body).Decode(&user)
		if err != nil {
			http.Error(w, "Некорректный запрос!", http.StatusBadRequest)
			fmt.Println("При извлечении данных из JSON произошла ошибка: ", err)
			return
		}

		if !(UserDataIsValid(&user)) {
			http.Error(w, "Некорректные данные!", http.StatusBadRequest)
			return
		}

		fmt.Println(user)

		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Пользователь с именем " + user.FirstName + " получен!"))
		return
	}

	w.Header().Set("Allow", http.MethodPost)
	http.Error(w, "Другие методы не доступны!", http.StatusMethodNotAllowed)
}
