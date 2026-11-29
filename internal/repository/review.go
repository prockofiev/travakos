package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrReviewNotFound      = errors.New("отзыв не найден")
	ErrReviewAlreadyExists = errors.New("отзыв на этот заказ уже существует")
)

type Review struct {
	ReviewID int64     `json:"review_id"`
	Grade    int16     `json:"grade"`
	Date     time.Time `json:"date"`
	Review   string    `json:"review"`
	ClientID int64     `json:"client_id"`
	OrderID  int64     `json:"order_id"`
}

type ReviewRepository struct {
	db *pgxpool.Pool
}

func NewReviewRepository(db *pgxpool.Pool) *ReviewRepository {
	return &ReviewRepository{
		db: db,
	}
}

const reviewSelectColumns = `
	review_id,
	grade,
	date,
	review,
	client_id,
	order_id
`

type reviewScanner interface {
	Scan(dest ...any) error
}

func scanReview(row reviewScanner) (Review, error) {
	var review Review

	err := row.Scan(
		&review.ReviewID,
		&review.Grade,
		&review.Date,
		&review.Review,
		&review.ClientID,
		&review.OrderID,
	)
	if err != nil {
		return Review{}, err
	}

	return review, nil
}

func (r *ReviewRepository) CreateReview(ctx context.Context, clientID, orderID int64, grade int16, text string) (int64, error) {
	var reviewID int64

	err := r.db.QueryRow(ctx, `
		INSERT INTO reviews (grade, review, client_id, order_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (order_id) DO NOTHING
		RETURNING review_id
	`, grade, text, clientID, orderID).Scan(&reviewID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrReviewAlreadyExists
		}

		return 0, fmt.Errorf("Ошибка создания отзыва: %w", err)
	}

	return reviewID, nil
}

func (r *ReviewRepository) GetReviewsByMaster(ctx context.Context, masterID int64) ([]Review, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			r.review_id,
			r.grade,
			r.date,
			r.review,
			r.client_id,
			r.order_id
		FROM reviews r
		JOIN orders o ON o.order_id = r.order_id
		WHERE o.master_id = $1
		ORDER BY r.date DESC
	`, masterID)
	if err != nil {
		return nil, fmt.Errorf("Ошибка получения отзывов мастера: %w", err)
	}
	defer rows.Close()

	reviews := make([]Review, 0)

	for rows.Next() {
		review, err := scanReview(rows)
		if err != nil {
			return nil, fmt.Errorf("Ошибка чтения отзыва: %w", err)
		}

		reviews = append(reviews, review)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Ошибка чтения отзывов мастера: %w", err)
	}

	return reviews, nil
}

func (r *ReviewRepository) GetReviewByID(ctx context.Context, id int64) (Review, error) {
	row := r.db.QueryRow(ctx, `SELECT `+reviewSelectColumns+` FROM reviews WHERE review_id = $1`, id)

	review, err := scanReview(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Review{}, ErrReviewNotFound
		}

		return Review{}, fmt.Errorf("Ошибка получения отзыва: %w", err)
	}

	return review, nil
}

func (r *ReviewRepository) GetReviewByOrderID(ctx context.Context, orderID int64) (Review, error) {
	row := r.db.QueryRow(ctx, `SELECT `+reviewSelectColumns+` FROM reviews WHERE order_id = $1`, orderID)

	review, err := scanReview(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Review{}, ErrReviewNotFound
		}

		return Review{}, fmt.Errorf("Ошибка получения отзыва по заказу: %w", err)
	}

	return review, nil
}

func (r *ReviewRepository) UpdateReview(ctx context.Context, reviewID, clientID int64, grade int16, text string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE reviews
		SET grade = $1,
		    review = $2
		WHERE review_id = $3
		  AND client_id = $4
	`, grade, text, reviewID, clientID)
	if err != nil {
		return fmt.Errorf("Ошибка обновления отзыва: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrReviewNotFound
	}

	return nil
}

func (r *ReviewRepository) DeleteReview(ctx context.Context, reviewID int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM reviews WHERE review_id = $1`, reviewID)
	if err != nil {
		return fmt.Errorf("Ошибка удаления отзыва: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrReviewNotFound
	}

	return nil
}
