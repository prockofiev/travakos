package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"travakos/internal/middleware"
	"travakos/internal/repository"
)

const (
	priceRoughPer100      = 300.0
	priceGentlePer100     = 500.0
	priceCollectionPer100 = 150.0
	minOrderPrice         = 1000.0
	maxOrderNoteLength    = 1000
	maxOrderRegionLength  = 200
	maxOrderCityLength    = 200
	maxOrderStreetLength  = 300
)

type OrderHandler struct {
	orders *repository.OrderRepository
	users  *repository.UserRepository
}

func NewOrderHandler(orders *repository.OrderRepository, users *repository.UserRepository) *OrderHandler {
	return &OrderHandler{
		orders: orders,
		users:  users,
	}
}

type CalculateOrderRequest struct {
	Points          []repository.GeoPoint   `json:"points"`
	ExclusionZones  [][]repository.GeoPoint `json:"exclusion_zones"`
	MowingType      int16                   `json:"mowing_type"`
	GrassHeight     int16                   `json:"grass_height"`
	GrassCollection bool                    `json:"grass_collection"`
}

type CreateOrderRequest struct {
	Region          string                  `json:"region"`
	City            string                  `json:"city"`
	StreetAddress   string                  `json:"street_address"`
	Note            string                  `json:"note"`
	ExecStart       time.Time               `json:"exec_start"`
	ExecEnd         time.Time               `json:"exec_end"`
	Points          []repository.GeoPoint   `json:"points"`
	ExclusionZones  [][]repository.GeoPoint `json:"exclusion_zones"`
	MowingType      int16                   `json:"mowing_type"`
	GrassHeight     int16                   `json:"grass_height"`
	GrassCollection bool                    `json:"grass_collection"`
	ClientID        *int64                  `json:"client_id"`
}

type UpdateOrderRequest struct {
	Region          *string                 `json:"region"`
	City            *string                 `json:"city"`
	StreetAddress   *string                 `json:"street_address"`
	Note            *string                 `json:"note"`
	ExecStart       *time.Time              `json:"exec_start"`
	ExecEnd         *time.Time              `json:"exec_end"`
	Points          []repository.GeoPoint   `json:"points"`
	ExclusionZones  [][]repository.GeoPoint `json:"exclusion_zones"`
	MowingType      *int16                  `json:"mowing_type"`
	GrassHeight     *int16                  `json:"grass_height"`
	GrassCollection *bool                   `json:"grass_collection"`
}

func (h *OrderHandler) CalculatePrice(w http.ResponseWriter, r *http.Request) {
	var req CalculateOrderRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	if err := validateOrderGeometry(req.Points, req.ExclusionZones); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := validateMowingParameters(req.MowingType, req.GrassHeight); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	square := calculateOrderSquare(req.Points, req.ExclusionZones)
	if square <= 0 {
		http.Error(w, "Не удалось вычислить площадь зоны покоса", http.StatusBadRequest)
		return
	}

	price := calculateOrderPrice(square, req.MowingType, req.GrassHeight, req.GrassCollection)

	writeJSON(w, http.StatusOK, map[string]any{
		"price":  price,
		"square": square,
	})
}

func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	clientID, role := getAuth(r)
	if role != 1 && role != 3 {
		http.Error(w, "Создавать заказы может только клиент или администратор", http.StatusForbidden)
		return
	}

	var req CreateOrderRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	if role == 3 {
		if req.ClientID == nil || *req.ClientID <= 0 {
			http.Error(w, "Укажите клиента для заказа", http.StatusBadRequest)
			return
		}

		client, err := h.users.GetUserByID(r.Context(), int(*req.ClientID))
		if err != nil {
			http.Error(w, "Клиент не найден", http.StatusBadRequest)
			return
		}

		if client.Role != 1 {
			http.Error(w, "Выбранный пользователь не является клиентом", http.StatusBadRequest)
			return
		}

		clientID = *req.ClientID
	}

	input := repository.CreateOrderInput{
		Region:          strings.TrimSpace(req.Region),
		City:            strings.TrimSpace(req.City),
		StreetAddress:   strings.TrimSpace(req.StreetAddress),
		Note:            strings.TrimSpace(req.Note),
		Points:          req.Points,
		ExclusionZones:  req.ExclusionZones,
		MowingType:      req.MowingType,
		GrassHeight:     req.GrassHeight,
		GrassCollection: req.GrassCollection,
		ExecStart:       req.ExecStart,
		ExecEnd:         req.ExecEnd,
	}

	if err := validateOrderInput(input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := validateStartNotInPast(input.ExecStart); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	square := calculateOrderSquare(input.Points, input.ExclusionZones)
	if square <= 0 {
		http.Error(w, "Не удалось вычислить площадь зоны покоса", http.StatusBadRequest)
		return
	}

	price := calculateOrderPrice(square, input.MowingType, input.GrassHeight, input.GrassCollection)

	orderID, err := h.orders.CreateOrder(r.Context(), clientID, input, square, price)
	if err != nil {
		http.Error(w, "Ошибка создания заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"order_id": orderID,
		"price":    price,
		"square":   square,
		"message":  "Заказ успешно создан",
	})
}

func (h *OrderHandler) Patch(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID, role := getAuth(r)

	order, err := h.orders.GetOrderByID(r.Context(), orderID)
	if err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			http.Error(w, "Заказ не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка получения заказа", http.StatusInternalServerError)
		return
	}

	if role == 1 {
		if order.ClientID != userID {
			http.Error(w, "Недостаточно прав для изменения заказа", http.StatusForbidden)
			return
		}

		if order.Status != repository.StatusProcessing && order.Status != repository.StatusPublished {
			http.Error(w, "Нельзя изменить заказ в текущем статусе", http.StatusConflict)
			return
		}
	} else if role != 3 {
		http.Error(w, "Недостаточно прав для изменения заказа", http.StatusForbidden)
		return
	}

	var req UpdateOrderRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}

	input := repository.CreateOrderInput{
		Region:          order.Region,
		City:            order.City,
		StreetAddress:   order.StreetAddress,
		Note:            order.Note,
		Points:          order.Points,
		ExclusionZones:  order.ExclusionZones,
		MowingType:      order.MowingType,
		GrassHeight:     order.GrassHeight,
		GrassCollection: order.GrassCollection,
		ExecStart:       order.ExecStart,
		ExecEnd:         order.ExecEnd,
	}

	if req.Region != nil {
		input.Region = strings.TrimSpace(*req.Region)
	}

	if req.City != nil {
		input.City = strings.TrimSpace(*req.City)
	}

	if req.StreetAddress != nil {
		input.StreetAddress = strings.TrimSpace(*req.StreetAddress)
	}

	if req.Note != nil {
		input.Note = strings.TrimSpace(*req.Note)
	}

	if req.ExecStart != nil {
		input.ExecStart = *req.ExecStart
	}

	if req.ExecEnd != nil {
		input.ExecEnd = *req.ExecEnd
	}

	if req.Points != nil {
		input.Points = req.Points
	}

	if req.ExclusionZones != nil {
		input.ExclusionZones = req.ExclusionZones
	}

	if req.MowingType != nil {
		input.MowingType = *req.MowingType
	}

	if req.GrassHeight != nil {
		input.GrassHeight = *req.GrassHeight
	}

	if req.GrassCollection != nil {
		input.GrassCollection = *req.GrassCollection
	}

	if err := validateOrderInput(input); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.ExecStart != nil &&
		!req.ExecStart.Truncate(time.Minute).Equal(order.ExecStart.Truncate(time.Minute)) {
		if err := validateStartNotInPast(input.ExecStart); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	square := calculateOrderSquare(input.Points, input.ExclusionZones)
	if square <= 0 {
		http.Error(w, "Не удалось вычислить площадь зоны покоса", http.StatusBadRequest)
		return
	}

	price := calculateOrderPrice(square, input.MowingType, input.GrassHeight, input.GrassCollection)

	newStatus := order.Status
	if role == 1 {
		newStatus = repository.StatusProcessing
	}

	if err := h.orders.UpdateOrder(r.Context(), orderID, input, square, price, newStatus); err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			http.Error(w, "Заказ не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка обновления заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"order_id": orderID,
		"price":    price,
		"square":   square,
		"status":   newStatus,
		"message":  "Заказ обновлён",
	})
}

func (h *OrderHandler) Pay(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID, role := getAuth(r)
	if role != 1 {
		http.Error(w, "Оплачивать заказы может только клиент", http.StatusForbidden)
		return
	}

	if err := h.orders.PayOrder(r.Context(), orderID, userID); err != nil {
		if errors.Is(err, repository.ErrOrderStatusConflict) {
			http.Error(w, "Оплатить можно только выполненный и ещё не оплаченный заказ", http.StatusConflict)
			return
		}

		http.Error(w, "Ошибка оплаты заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message":        "Заказ оплачен",
		"payment_status": repository.PaymentPaid,
	})
}

func (h *OrderHandler) GetOrders(w http.ResponseWriter, r *http.Request) {
	userID, role := getAuth(r)

	orders, err := h.orders.GetOrders(r.Context(), role, userID)
	if err != nil {
		http.Error(w, "Ошибка получения списка заказов", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, orders)
}

func (h *OrderHandler) GetOrderByID(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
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

	writeJSON(w, http.StatusOK, order)
}

func (h *OrderHandler) DeleteOrderByID(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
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

	if role == 1 {
		if order.ClientID != userID {
			http.Error(w, "Недостаточно прав для удаления заказа", http.StatusForbidden)
			return
		}

		if order.Status != repository.StatusProcessing && order.Status != repository.StatusPublished {
			http.Error(w, "Нельзя удалить заказ в текущем статусе", http.StatusConflict)
			return
		}
	} else if role != 3 {
		http.Error(w, "Недостаточно прав для удаления заказа", http.StatusForbidden)
		return
	}

	if err := h.orders.DeleteOrderByID(r.Context(), orderID); err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			http.Error(w, "Заказ не найден", http.StatusNotFound)
			return
		}

		http.Error(w, "Ошибка удаления заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Заказ успешно удалён",
	})
}

func (h *OrderHandler) Publish(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID, role := getAuth(r)

	if err := h.orders.PublishOrder(r.Context(), orderID, userID, role == 3); err != nil {
		if errors.Is(err, repository.ErrOrderStatusConflict) {
			http.Error(w, "Заказ не найден или уже опубликован", http.StatusConflict)
			return
		}

		http.Error(w, "Ошибка публикации заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Заказ опубликован",
	})
}

func (h *OrderHandler) Accept(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID, _ := getAuth(r)

	if err := h.orders.AcceptOrder(r.Context(), orderID, userID); err != nil {
		if errors.Is(err, repository.ErrOrderStatusConflict) {
			http.Error(w, "Заказ уже принят или недоступен", http.StatusConflict)
			return
		}

		http.Error(w, "Ошибка принятия заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Заказ принят в работу",
	})
}

func (h *OrderHandler) Start(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID, _ := getAuth(r)

	if err := h.orders.StartOrder(r.Context(), orderID, userID); err != nil {
		if errors.Is(err, repository.ErrOrderStatusConflict) {
			http.Error(w, "Заказ не найден или не может быть начат", http.StatusConflict)
			return
		}

		http.Error(w, "Ошибка начала выполнения заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Выполнение заказа начато",
	})
}

func (h *OrderHandler) Complete(w http.ResponseWriter, r *http.Request) {
	orderID, err := parseOrderID(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	userID, _ := getAuth(r)

	if err := h.orders.CompleteOrder(r.Context(), orderID, userID); err != nil {
		if errors.Is(err, repository.ErrOrderStatusConflict) {
			http.Error(w, "Заказ не найден или не может быть завершён", http.StatusConflict)
			return
		}

		http.Error(w, "Ошибка завершения заказа", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Заказ завершён",
	})
}

func getAuth(r *http.Request) (int64, int16) {
	userID, _ := r.Context().Value(middleware.UserIDKey).(int64)
	role, _ := r.Context().Value(middleware.RoleKey).(int16)
	return userID, role
}

func parseOrderID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("ID должен быть положительным числом")
	}

	return id, nil
}

func canViewOrder(role int16, userID int64, order repository.Order) bool {
	switch role {
	case 3:
		return true
	case 1:
		return order.ClientID == userID
	case 2:
		if order.Status == repository.StatusPublished {
			return true
		}

		return order.MasterID != nil && *order.MasterID == userID
	default:
		return false
	}
}

func validateOrderInput(input repository.CreateOrderInput) error {
	if input.Region == "" {
		return errors.New("Не указан регион")
	}

	if input.City == "" {
		return errors.New("Не указан город")
	}

	if input.StreetAddress == "" {
		return errors.New("Не указана улица и дом")
	}

	if len([]rune(input.Region)) > maxOrderRegionLength {
		return errors.New("Регион слишком длинный")
	}

	if len([]rune(input.City)) > maxOrderCityLength {
		return errors.New("Город слишком длинный")
	}

	if len([]rune(input.StreetAddress)) > maxOrderStreetLength {
		return errors.New("Улица и дом слишком длинные")
	}

	if len([]rune(input.Note)) > maxOrderNoteLength {
		return errors.New("Комментарий слишком длинный")
	}

	if input.ExecStart.IsZero() || input.ExecEnd.IsZero() {
		return errors.New("Не указан диапазон времени выполнения")
	}

	if !input.ExecEnd.After(input.ExecStart) {
		return errors.New("Окончание работ должно быть позже начала")
	}

	if err := validateOrderGeometry(input.Points, input.ExclusionZones); err != nil {
		return err
	}

	if err := validateMowingParameters(input.MowingType, input.GrassHeight); err != nil {
		return err
	}

	return nil
}

func validateStartNotInPast(start time.Time) error {
	if start.Before(time.Now().Add(-5 * time.Minute)) {
		return errors.New("Начало работ не может быть в прошлом")
	}

	return nil
}

func validateOrderGeometry(points []repository.GeoPoint, exclusions [][]repository.GeoPoint) error {
	if err := validateGeoRing(points, "Зона покоса"); err != nil {
		return err
	}

	for i, zone := range exclusions {
		if err := validateGeoRing(zone, fmt.Sprintf("Исключаемый объект %d", i+1)); err != nil {
			return err
		}
	}

	return nil
}

func validateGeoRing(points []repository.GeoPoint, name string) error {
	if len(points) < 3 {
		return fmt.Errorf("%s должен содержать минимум 3 точки", name)
	}

	for _, point := range points {
		if point.Lat < -90 || point.Lat > 90 || point.Lng < -180 || point.Lng > 180 {
			return fmt.Errorf("%s содержит некорректные координаты", name)
		}
	}

	return nil
}

func validateMowingParameters(mowingType, grassHeight int16) error {
	if mowingType != repository.MowingRough && mowingType != repository.MowingGentle {
		return errors.New("Некорректный тип покоса")
	}

	if grassHeight < 1 || grassHeight > 4 {
		return errors.New("Некорректная высота травы")
	}

	return nil
}

func calculateOrderSquare(points []repository.GeoPoint, exclusions [][]repository.GeoPoint) float64 {
	square := repository.PolygonAreaM2(points)

	for _, zone := range exclusions {
		square -= repository.PolygonAreaM2(zone)
	}

	if square < 0 {
		square = 0
	}

	return math.Round(square*100) / 100
}

func calculateOrderPrice(square float64, mowingType, grassHeight int16, grassCollection bool) float64 {
	rate := priceRoughPer100
	if mowingType == repository.MowingGentle {
		rate = priceGentlePer100
	}

	heightCoefficient := 1.0

	switch grassHeight {
	case 2:
		heightCoefficient = 1.2
	case 3:
		heightCoefficient = 1.5
	case 4:
		heightCoefficient = 2.0
	}

	total := square / 100 * rate * heightCoefficient

	if grassCollection {
		total += square / 100 * priceCollectionPer100
	}

	if total < minOrderPrice {
		total = minOrderPrice
	}

	return math.Ceil(total)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
