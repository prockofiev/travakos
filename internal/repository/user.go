package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	UserID       int64  `json:"user_id"`
	LastName     string `json:"last_name"`
	FirstName    string `json:"first_name"`
	MiddleName   string `json:"middle_name"`
	Phone        string `json:"phone"`
	Email        string `json:"email"`
	HashPassword string `json:"hash_password"`
	Role         int16  `json:"role"`
}

type UserRepository struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{
		db: db,
	}
}

func (r *UserRepository) CreateUser(ctx context.Context, user User) (int64, error) {
	var userID int64

	var middleName any
	if user.MiddleName != "" {
		middleName = user.MiddleName
	}

	err := r.db.QueryRow(ctx, `INSERT INTO users (last_name, first_name, middle_name, phone, email, hash_password, role) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING user_id`, user.LastName, user.FirstName, middleName, user.Phone, user.Email, user.HashPassword, user.Role).Scan(&userID)

	if err != nil {
		return 0, fmt.Errorf("Ошибка создания пользователя: %w", err)
	}

	return userID, nil
}

func (r *UserRepository) GetUsers(ctx context.Context) ([]User, error) {

	rows, err := r.db.Query(ctx, `SELECT user_id, last_name, first_name, COALESCE(middle_name, ''), phone, email, role FROM users ORDER BY user_id`)

	if err != nil {
		return nil, fmt.Errorf("Ошибка получения пользователей: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)

	for rows.Next() {
		var user User
		err := rows.Scan(&user.UserID, &user.LastName, &user.FirstName, &user.MiddleName, &user.Phone, &user.Email, &user.Role)
		if err != nil {
			return nil, fmt.Errorf("Ошибка чтения пользователя: %w", err)
		}

		users = append(users, user)
	}
	return users, nil
}

func (r *UserRepository) GetUserByID(ctx context.Context, id int) (User, error) {

	row := r.db.QueryRow(ctx, `SELECT user_id, last_name, first_name, COALESCE(middle_name, ''), phone, email, role FROM users WHERE user_id = $1`, id)

	var user User
	err := row.Scan(&user.UserID, &user.LastName, &user.FirstName, &user.MiddleName, &user.Phone, &user.Email, &user.Role)
	if err != nil {
		return User{}, fmt.Errorf("Ошибка чтения пользователя: %w", err)
	}

	return user, nil
}

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (User, error) {

	row := r.db.QueryRow(ctx, `SELECT user_id, last_name, first_name, COALESCE(middle_name, ''), phone, email, hash_password, role FROM users WHERE email = $1`, email)

	var user User
	err := row.Scan(&user.UserID, &user.LastName, &user.FirstName, &user.MiddleName, &user.Phone, &user.Email, &user.HashPassword, &user.Role)
	if err != nil {
		return User{}, fmt.Errorf("Ошибка чтения пользователя: %w", err)
	}

	return user, nil
}

func (r *UserRepository) DeleteUserByID(ctx context.Context, id int) error {
	_, err := r.db.Exec(ctx, `DELETE FROM users WHERE user_id = $1`, id)
	if err != nil {
		return fmt.Errorf("Не удалось удалить пользователя: %w", err)
	}

	return nil
}

type UpdateUserInput struct {
	LastName     *string `json:"last_name"`
	FirstName    *string `json:"first_name"`
	MiddleName   *string `json:"middle_name"`
	Phone        *string `json:"phone"`
	Email        *string `json:"email"`
	HashPassowrd *string `json:"hash_password"`
	Role         *int16  `json:"role"`
}

func (r *UserRepository) PatchUserByID(ctx context.Context, userID int, input UpdateUserInput) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET last_name = COALESCE($1, last_name), first_name = COALESCE($2, first_name), middle_name = COALESCE($3, middle_name), phone = COALESCE($4, phone), email = COALESCE($5, email), role = COALESCE($6, role) WHERE user_id = $7`,
		input.LastName, input.FirstName, input.MiddleName, input.Phone, input.Email, input.Role, userID)
	if err != nil {
		return fmt.Errorf("Ошибка обновления данных пользователя: %w", err)
	}

	return nil
}
