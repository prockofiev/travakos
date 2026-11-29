package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"travakos/internal/repository"
)

const maxReviewLength = 2000

type ReviewHandler struct {
	reviews *repository.ReviewRepository
	orders  *repository.OrderRepository
}

func NewReviewHandler(reviews *repository.ReviewRepository, orders *repository.OrderRepository) *ReviewHandler {
	return &ReviewHandler{
		reviews: reviews,
		orders:  orders,
	}
}

type CreateReviewRequest struct {
	Grade  int16  `json:"grade"`
	Review string `json:"review"`
}

type UpdateReviewRequest struct {
	Grade  *int16  `json:"grade"`
	Review *string `json:"review"`
}

func (h *ReviewHandler) Create(w http.ResponseWriter, r *http.Request) {
	orderID, err := parsePathID(r, "order_id")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID, role := getAuth(r)
	if role != 1 {
		http.Error(w, "Оставлять отзывы может только клиент", http.StatusForbidden)
		return
	}

	order, err := h.orders.GetOrderByID(r.Context(), orderID)
	if err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			http.Error(w, "Заказ не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка получения заказа", http.StatusInternalServerError)
		return
	}

	if order.ClientID != userID {
		http.Error(w, "Недостаточно прав для отзыва на этот заказ", http.StatusForbidden)
		return
	}

	if order.MasterID == nil {
		http.Error(w, "У заказа ещё нет мастера", http.StatusBadRequest)
		return
	}

	if order.Status != repository.StatusCompleted && order.Status != repository.StatusFailed {
		http.Error(w, "Отзыв можно оставить только после завершения заказа", http.StatusBadRequest)
		return
	}

	var req CreateReviewRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	grade, text, err := validateReviewData(req.Grade, req.Review)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	reviewID, err := h.reviews.CreateReview(r.Context(), userID, orderID, grade, text)
	if err != nil {
		if errors.Is(err, repository.ErrReviewAlreadyExists) {
			http.Error(w, "Отзыв на этот заказ уже существует", http.StatusConflict)
			return
		}

		http.Error(w, "Ошибка создания отзыва", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"review_id": reviewID,
		"message":   "Отзыв успешно создан",
	})
}

func (h *ReviewHandler) GetByOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := parsePathID(r, "order_id")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	order, err := h.orders.GetOrderByID(r.Context(), orderID)
	if err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			http.Error(w, "Заказ не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка получения заказа", http.StatusInternalServerError)
		return
	}

	userID, role := getAuth(r)
	if !canViewOrder(role, userID, order) {
		http.Error(w, "Недостаточно прав для просмотра заказа", http.StatusForbidden)
		return
	}

	review, err := h.reviews.GetReviewByOrderID(r.Context(), orderID)
	if err != nil {
		if errors.Is(err, repository.ErrReviewNotFound) {
			http.Error(w, "Отзыв не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка получения отзыва", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, review)
}

func (h *ReviewHandler) GetByMaster(w http.ResponseWriter, r *http.Request) {
	masterID, err := parsePathID(r, "user_id")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	reviews, err := h.reviews.GetReviewsByMaster(r.Context(), masterID)
	if err != nil {
		http.Error(w, "Ошибка получения отзывов мастера", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, reviews)
}

func (h *ReviewHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	reviewID, err := parsePathID(r, "review_id")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	review, err := h.reviews.GetReviewByID(r.Context(), reviewID)
	if err != nil {
		if errors.Is(err, repository.ErrReviewNotFound) {
			http.Error(w, "Отзыв не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка получения отзыва", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, review)
}

func (h *ReviewHandler) Patch(w http.ResponseWriter, r *http.Request) {
	reviewID, err := parsePathID(r, "review_id")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	review, err := h.reviews.GetReviewByID(r.Context(), reviewID)
	if err != nil {
		if errors.Is(err, repository.ErrReviewNotFound) {
			http.Error(w, "Отзыв не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка получения отзыва", http.StatusInternalServerError)
		return
	}

	userID, role := getAuth(r)

	if role == 1 && review.ClientID != userID {
		http.Error(w, "Недостаточно прав для изменения отзыва", http.StatusForbidden)
		return
	}

	if role != 1 && role != 3 {
		http.Error(w, "Недостаточно прав для изменения отзыва", http.StatusForbidden)
		return
	}

	var req UpdateReviewRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	grade := review.Grade
	if req.Grade != nil {
		grade = *req.Grade
	}

	text := review.Review
	if req.Review != nil {
		text = *req.Review
	}

	grade, text, err = validateReviewData(grade, text)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := h.reviews.UpdateReview(r.Context(), reviewID, review.ClientID, grade, text); err != nil {
		if errors.Is(err, repository.ErrReviewNotFound) {
			http.Error(w, "Отзыв не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка обновления отзыва", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Отзыв обновлён",
	})
}

func (h *ReviewHandler) Delete(w http.ResponseWriter, r *http.Request) {
	reviewID, err := parsePathID(r, "review_id")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	review, err := h.reviews.GetReviewByID(r.Context(), reviewID)
	if err != nil {
		if errors.Is(err, repository.ErrReviewNotFound) {
			http.Error(w, "Отзыв не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка получения отзыва", http.StatusInternalServerError)
		return
	}

	userID, role := getAuth(r)

	if role == 1 && review.ClientID != userID {
		http.Error(w, "Недостаточно прав для удаления отзыва", http.StatusForbidden)
		return
	}

	if role != 1 && role != 3 {
		http.Error(w, "Недостаточно прав для удаления отзыва", http.StatusForbidden)
		return
	}

	if err := h.reviews.DeleteReview(r.Context(), reviewID); err != nil {
		if errors.Is(err, repository.ErrReviewNotFound) {
			http.Error(w, "Отзыв не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка удаления отзыва", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Отзыв удалён",
	})
}

func validateReviewData(grade int16, text string) (int16, string, error) {
	text = strings.TrimSpace(text)

	if grade < 1 || grade > 5 {
		return 0, "", errors.New("Оценка должна быть от 1 до 5")
	}

	if text == "" {
		return 0, "", errors.New("Текст отзыва не может быть пустым")
	}

	if len([]rune(text)) > maxReviewLength {
		return 0, "", errors.New("Текст отзыва слишком длинный")
	}

	return grade, text, nil
}

func parsePathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("ID должен быть положительным числом")
	}

	return id, nil
}
