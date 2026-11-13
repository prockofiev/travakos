package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	UserID       int64
	LastName     string
	FirstName    string
	MiddleName   string
	Phone        string
	Email        string
	HashPassword string
	Role         int16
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

func (r *UserRepository) DeleteUserByID(ctx context.Context, id int) error {
	_, err := r.db.Exec(ctx, `DELETE FROM users WHERE user_id = $1`, id)
	if err != nil {
		return fmt.Errorf("Не удалось удалить пользователя: %w", err)
	}

	return nil
}
