package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"travakos/internal/database"
	"travakos/internal/handlers"
	"travakos/internal/middleware"
	"travakos/internal/repository"

	"github.com/joho/godotenv"
)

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

	if err := database.Migrate(context.Background(), dbURL); err != nil {
		fmt.Println("Ошибка миграции БД:", err)
		return
	}

	fmt.Println("Миграции базы данных применены!")

	userRepository := repository.NewUserRepository(pool)
	userHandler := handlers.NewUserHandler(userRepository)
	authHandler := handlers.NewAuthHandler(userRepository)
	orderRepository := repository.NewOrderRepository(pool)
	orderHandler := handlers.NewOrderHandler(orderRepository, userRepository)
	reviewRepository := repository.NewReviewRepository(pool)
	reviewHandler := handlers.NewReviewHandler(reviewRepository, orderRepository)

	http.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/favicon.ico")
	})

	http.HandleFunc("/", home)
	http.HandleFunc("GET /account", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/account.html")
	})

	http.HandleFunc("GET /help", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/help.html")
	})

	http.HandleFunc("GET /auth/login", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/login.html")
	})

	http.HandleFunc("GET /auth/register", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/register.html")
	})

	http.HandleFunc("POST /auth/login", authHandler.Login)
	http.HandleFunc("POST /auth/register", authHandler.Register)
	http.HandleFunc("POST /auth/refresh", authHandler.Refresh)
	http.HandleFunc("POST /auth/logout", authHandler.Logout)

	http.HandleFunc("GET /users", middleware.RequireRole(3)(userHandler.GetUsers))
	http.HandleFunc("POST /users", middleware.RequireRole(3)(userHandler.Create))

	http.HandleFunc("GET /users/{id}", middleware.RequireRole(1, 2, 3)(userHandler.GetUserByID))
	http.HandleFunc("PATCH /users/{id}", middleware.RequireRole(1, 2, 3)(userHandler.PatchUserByID))
	http.HandleFunc("DELETE /users/{id}", middleware.RequireRole(1, 2, 3)(userHandler.DeleteUserByID))

	http.HandleFunc("POST /orders/calculate", middleware.RequireRole(1, 3)(orderHandler.CalculatePrice))
	http.HandleFunc("GET /orders", middleware.RequireRole(1, 2, 3)(orderHandler.GetOrders))
	http.HandleFunc("POST /orders", middleware.RequireRole(1)(orderHandler.Create))
	http.HandleFunc("GET /orders/{id}", middleware.RequireRole(1, 2, 3)(orderHandler.GetOrderByID))
	http.HandleFunc("PATCH /orders/{id}", middleware.RequireRole(1, 3)(orderHandler.Patch))
	http.HandleFunc("DELETE /orders/{id}", middleware.RequireRole(1, 3)(orderHandler.DeleteOrderByID))
	http.HandleFunc("POST /orders/{id}/publish", middleware.RequireRole(3)(orderHandler.Publish))
	http.HandleFunc("POST /orders/{id}/accept", middleware.RequireRole(2)(orderHandler.Accept))
	http.HandleFunc("POST /orders/{id}/start", middleware.RequireRole(2)(orderHandler.Start))
	http.HandleFunc("POST /orders/{id}/complete", middleware.RequireRole(2)(orderHandler.Complete))
	http.HandleFunc("POST /orders/{id}/payment", middleware.RequireRole(1)(orderHandler.Pay))

	http.HandleFunc("GET /masters/{user_id}/reviews", middleware.RequireRole(1, 2, 3)(reviewHandler.GetByMaster))
	http.HandleFunc("GET /orders/{order_id}/reviews", middleware.RequireRole(1, 2, 3)(reviewHandler.GetByOrder))
	http.HandleFunc("POST /orders/{order_id}/reviews", middleware.RequireRole(1)(reviewHandler.Create))
	http.HandleFunc("GET /reviews/{review_id}", middleware.RequireRole(1, 2, 3)(reviewHandler.GetByID))
	http.HandleFunc("PATCH /reviews/{review_id}", middleware.RequireRole(1, 3)(reviewHandler.Patch))
	http.HandleFunc("DELETE /reviews/{review_id}", middleware.RequireRole(1, 3)(reviewHandler.Delete))

	http.HandleFunc("GET /orders/create", middleware.RequireRole(1)(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/order-create.html")
	}))

	http.HandleFunc("GET /orders/{id}/view", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/order-detail.html")
	})

	err = http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Println("При запуске сервера произошла ошибка:", err)
	}
}

func home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {

		if r.Method == http.MethodGet {
			http.ServeFile(w, r, "./static/home.html")
			return
		}

		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Другие методы не доступны!", http.StatusMethodNotAllowed)

	} else {
		http.Error(w, "404 Страница не найдена!", http.StatusNotFound)
	}
}
