package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"travakos/internal/auth"
	"travakos/internal/config"
	"travakos/internal/database"
	"travakos/internal/handlers"
	"travakos/internal/middleware"
	"travakos/internal/repository"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.New()
	if err != nil {
		return fmt.Errorf("Ошибка загрузки конфигурации: %w", err)
	}

	db := database.DB{}
	defer db.Close()

	if err := db.Init(context.Background(), cfg.DatabaseURL); err != nil {
		return fmt.Errorf("Ошибка подключения к БД: %w", err)
	}

	jwtService, err := auth.NewService(cfg.JWTSecret)
	if err != nil {
		return fmt.Errorf("Ошибка создания JWT сервиса: %w", err)
	}

	userRepository := repository.NewUserRepository(db.Pool)
	userHandler := handlers.NewUserHandler(userRepository)
	authHandler := handlers.NewAuthHandler(userRepository, jwtService)
	orderRepository := repository.NewOrderRepository(db.Pool)
	orderHandler := handlers.NewOrderHandler(orderRepository, userRepository)
	reviewRepository := repository.NewReviewRepository(db.Pool)
	reviewHandler := handlers.NewReviewHandler(reviewRepository, orderRepository)

	http.HandleFunc("GET /", handlers.Home)
	http.HandleFunc("GET /favicon.ico", handlers.Favicon)
	http.HandleFunc("GET /account", handlers.Account)
	http.HandleFunc("GET /help", handlers.Help)
	http.HandleFunc("GET /auth/login", handlers.Login)
	http.HandleFunc("GET /auth/register", handlers.Register)
	http.HandleFunc("GET /orders/create", handlers.OrderCreate)
	http.HandleFunc("GET /orders/{id}/view", handlers.OrderDetail)

	http.HandleFunc("POST /auth/login", authHandler.Login)
	http.HandleFunc("POST /auth/register", authHandler.Register)
	http.HandleFunc("POST /auth/refresh", authHandler.Refresh)
	http.HandleFunc("POST /auth/logout", authHandler.Logout)

	http.HandleFunc("GET /users", middleware.RequireRole(jwtService, 3)(userHandler.GetUsers))
	http.HandleFunc("POST /users", middleware.RequireRole(jwtService, 3)(userHandler.Create))

	http.HandleFunc("GET /users/{id}", middleware.RequireRole(jwtService, 1, 2, 3)(userHandler.GetUserByID))
	http.HandleFunc("PATCH /users/{id}", middleware.RequireRole(jwtService, 1, 2, 3)(userHandler.PatchUserByID))
	http.HandleFunc("DELETE /users/{id}", middleware.RequireRole(jwtService, 1, 2, 3)(userHandler.DeleteUserByID))

	http.HandleFunc("POST /orders/calculate", middleware.RequireRole(jwtService, 1, 3)(orderHandler.CalculatePrice))
	http.HandleFunc("GET /orders", middleware.RequireRole(jwtService, 1, 2, 3)(orderHandler.GetOrders))
	http.HandleFunc("POST /orders", middleware.RequireRole(jwtService, 1)(orderHandler.Create))
	http.HandleFunc("GET /orders/{id}", middleware.RequireRole(jwtService, 1, 2, 3)(orderHandler.GetOrderByID))
	http.HandleFunc("PATCH /orders/{id}", middleware.RequireRole(jwtService, 1, 3)(orderHandler.Patch))
	http.HandleFunc("DELETE /orders/{id}", middleware.RequireRole(jwtService, 1, 3)(orderHandler.DeleteOrderByID))
	http.HandleFunc("POST /orders/{id}/publish", middleware.RequireRole(jwtService, 3)(orderHandler.Publish))
	http.HandleFunc("POST /orders/{id}/accept", middleware.RequireRole(jwtService, 2)(orderHandler.Accept))
	http.HandleFunc("POST /orders/{id}/start", middleware.RequireRole(jwtService, 2)(orderHandler.Start))
	http.HandleFunc("POST /orders/{id}/complete", middleware.RequireRole(jwtService, 2)(orderHandler.Complete))
	http.HandleFunc("POST /orders/{id}/payment", middleware.RequireRole(jwtService, 1)(orderHandler.Pay))

	http.HandleFunc("GET /masters/{user_id}/reviews", middleware.RequireRole(jwtService, 1, 2, 3)(reviewHandler.GetByMaster))
	http.HandleFunc("GET /orders/{order_id}/reviews", middleware.RequireRole(jwtService, 1, 2, 3)(reviewHandler.GetByOrder))
	http.HandleFunc("POST /orders/{order_id}/reviews", middleware.RequireRole(jwtService, 1)(reviewHandler.Create))
	http.HandleFunc("GET /reviews/{review_id}", middleware.RequireRole(jwtService, 1, 2, 3)(reviewHandler.GetByID))
	http.HandleFunc("PATCH /reviews/{review_id}", middleware.RequireRole(jwtService, 1, 3)(reviewHandler.Patch))
	http.HandleFunc("DELETE /reviews/{review_id}", middleware.RequireRole(jwtService, 1, 3)(reviewHandler.Delete))

	if err := http.ListenAndServe(":"+cfg.Port, nil); err != nil {
		return fmt.Errorf("при запуске сервера произошла ошибка: %w", err)
	}

	return nil
}
