package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	StatusProcessing int16 = 1
	StatusPublished  int16 = 2
	StatusAccepted   int16 = 3
	StatusInProgress int16 = 4
	StatusCompleted  int16 = 5
	StatusFailed     int16 = 6

	PaymentUnpaid   int16 = 1
	PaymentPaid     int16 = 2
	PaymentRefunded int16 = 3

	MowingRough  int16 = 1
	MowingGentle int16 = 2
)

var (
	ErrOrderNotFound       = errors.New("заказ не найден")
	ErrOrderStatusConflict = errors.New("заказ находится в другом статусе")
)

type GeoPoint struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type Order struct {
	OrderID         int64        `json:"order_id"`
	Date            time.Time    `json:"date"`
	Region          string       `json:"region"`
	City            string       `json:"city"`
	StreetAddress   string       `json:"street_address"`
	Points          []GeoPoint   `json:"points"`
	Square          float64      `json:"square"`
	Price           float64      `json:"price"`
	ClientID        int64        `json:"client_id"`
	MasterID        *int64       `json:"master_id"`
	Status          int16        `json:"status"`
	Note            string       `json:"note"`
	MowingType      int16        `json:"mowing_type"`
	GrassHeight     int16        `json:"grass_height"`
	GrassCollection bool         `json:"grass_collection"`
	ExecStart       time.Time    `json:"exec_start"`
	ExecEnd         time.Time    `json:"exec_end"`
	PaymentStatus   int16        `json:"payment_status"`
	ClientName      string       `json:"client_name"`
	MasterName      string       `json:"master_name"`
	ExclusionZones  [][]GeoPoint `json:"exclusion_zones"`
}

type CreateOrderInput struct {
	Region          string
	City            string
	StreetAddress   string
	Note            string
	Points          []GeoPoint
	ExclusionZones  [][]GeoPoint
	MowingType      int16
	GrassHeight     int16
	GrassCollection bool
	ExecStart       time.Time
	ExecEnd         time.Time
}

type OrderRepository struct {
	db *pgxpool.Pool
}

func NewOrderRepository(db *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{
		db: db,
	}
}

const orderSelectColumns = `
	o.order_id,
	o.date,
	o.region,
	o.city,
	o.street_address,
	o.points,
	o.square,
	o.price,
	o.client_id,
	o.master_id,
	o.status,
	COALESCE(o.note, ''),
	o.mowing_type,
	o.grass_height,
	o.grass_collection,
	o.exec_start,
	o.exec_end,
	o.payment_status,
	COALESCE(TRIM(BOTH ' ' FROM c.last_name || ' ' || c.first_name || ' ' || COALESCE(c.middle_name, '')), ''),
	COALESCE(TRIM(BOTH ' ' FROM m.last_name || ' ' || m.first_name || ' ' || COALESCE(m.middle_name, '')), '')
`

const orderFromClause = `
	FROM orders o
	LEFT JOIN users c ON c.user_id = o.client_id
	LEFT JOIN users m ON m.user_id = o.master_id
`

func (r *OrderRepository) CreateOrder(ctx context.Context, clientID int64, input CreateOrderInput, square, price float64) (int64, error) {
	pointsJSON, err := json.Marshal(input.Points)
	if err != nil {
		return 0, fmt.Errorf("Ошибка сериализации точек заказа: %w", err)
	}

	var note any
	if input.Note != "" {
		note = input.Note
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("Ошибка начала транзакции: %w", err)
	}

	defer tx.Rollback(ctx)

	var orderID int64

	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			region,
			city,
			street_address,
			points,
			square,
			price,
			client_id,
			status,
			note,
			mowing_type,
			grass_height,
			grass_collection,
			exec_start,
			exec_end
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING order_id
	`,
		input.Region,
		input.City,
		input.StreetAddress,
		string(pointsJSON),
		square,
		price,
		clientID,
		StatusProcessing,
		note,
		input.MowingType,
		input.GrassHeight,
		input.GrassCollection,
		input.ExecStart,
		input.ExecEnd,
	).Scan(&orderID)
	if err != nil {
		return 0, fmt.Errorf("Ошибка создания заказа: %w", err)
	}

	for _, zone := range input.ExclusionZones {
		zoneJSON, err := json.Marshal(zone)
		if err != nil {
			return 0, fmt.Errorf("Ошибка сериализации зоны исключения: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO order_exclusions (order_id, points, square)
			VALUES ($1, $2, $3)
		`, orderID, string(zoneJSON), PolygonAreaM2(zone))
		if err != nil {
			return 0, fmt.Errorf("Ошибка сохранения зоны исключения: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("Ошибка фиксации транзакции: %w", err)
	}

	return orderID, nil
}

func (r *OrderRepository) UpdateOrder(ctx context.Context, orderID int64, input CreateOrderInput, square, price float64, status int16) error {
	pointsJSON, err := json.Marshal(input.Points)
	if err != nil {
		return fmt.Errorf("Ошибка сериализации точек заказа: %w", err)
	}

	var note any
	if input.Note != "" {
		note = input.Note
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("Ошибка начала транзакции: %w", err)
	}

	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE orders
		SET region = $1,
		    city = $2,
		    street_address = $3,
		    points = $4,
		    square = $5,
		    price = $6,
		    note = $7,
		    mowing_type = $8,
		    grass_height = $9,
		    grass_collection = $10,
		    exec_start = $11,
		    exec_end = $12,
		    status = $13
		WHERE order_id = $14
	`,
		input.Region,
		input.City,
		input.StreetAddress,
		string(pointsJSON),
		square,
		price,
		note,
		input.MowingType,
		input.GrassHeight,
		input.GrassCollection,
		input.ExecStart,
		input.ExecEnd,
		status,
		orderID,
	)
	if err != nil {
		return fmt.Errorf("Ошибка обновления заказа: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrOrderNotFound
	}

	if _, err := tx.Exec(ctx, `DELETE FROM order_exclusions WHERE order_id = $1`, orderID); err != nil {
		return fmt.Errorf("Ошибка удаления старых зон исключения: %w", err)
	}

	for _, zone := range input.ExclusionZones {
		zoneJSON, err := json.Marshal(zone)
		if err != nil {
			return fmt.Errorf("Ошибка сериализации зоны исключения: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO order_exclusions (order_id, points, square)
			VALUES ($1, $2, $3)
		`, orderID, string(zoneJSON), PolygonAreaM2(zone))
		if err != nil {
			return fmt.Errorf("Ошибка сохранения зоны исключения: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("Ошибка фиксации транзакции: %w", err)
	}

	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOrder(row rowScanner) (Order, error) {
	var order Order
	var pointsJSON []byte
	var masterID sql.NullInt64

	err := row.Scan(
		&order.OrderID,
		&order.Date,
		&order.Region,
		&order.City,
		&order.StreetAddress,
		&pointsJSON,
		&order.Square,
		&order.Price,
		&order.ClientID,
		&masterID,
		&order.Status,
		&order.Note,
		&order.MowingType,
		&order.GrassHeight,
		&order.GrassCollection,
		&order.ExecStart,
		&order.ExecEnd,
		&order.PaymentStatus,
		&order.ClientName,
		&order.MasterName,
	)
	if err != nil {
		return Order{}, err
	}

	if masterID.Valid {
		value := masterID.Int64
		order.MasterID = &value
	}

	if err := json.Unmarshal(pointsJSON, &order.Points); err != nil {
		return Order{}, fmt.Errorf("Ошибка чтения точек заказа: %w", err)
	}

	order.ExclusionZones = make([][]GeoPoint, 0)

	return order, nil
}

func (r *OrderRepository) GetOrders(ctx context.Context, role int16, userID int64) ([]Order, error) {
	var query string
	var args []any

	switch role {
	case 1:
		query = `SELECT ` + orderSelectColumns + orderFromClause + ` WHERE o.client_id = $1 ORDER BY o.date DESC`
		args = []any{userID}
	case 2:
		query = `SELECT ` + orderSelectColumns + orderFromClause + ` WHERE o.status = $1 OR o.master_id = $2 ORDER BY o.date DESC`
		args = []any{StatusPublished, userID}
	case 3:
		query = `SELECT ` + orderSelectColumns + orderFromClause + ` ORDER BY o.date DESC`
	default:
		return nil, fmt.Errorf("Неизвестная роль: %d", role)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("Ошибка получения списка заказов: %w", err)
	}
	defer rows.Close()

	orders := make([]Order, 0)

	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("Ошибка чтения заказа: %w", err)
		}

		orders = append(orders, order)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Ошибка чтения списка заказов: %w", err)
	}

	for i := range orders {
		zones, err := r.getExclusionZones(ctx, orders[i].OrderID)
		if err != nil {
			return nil, err
		}

		orders[i].ExclusionZones = zones
	}

	return orders, nil
}

func (r *OrderRepository) GetOrderByID(ctx context.Context, id int64) (Order, error) {
	row := r.db.QueryRow(ctx, `SELECT `+orderSelectColumns+orderFromClause+` WHERE o.order_id = $1`, id)

	order, err := scanOrder(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrOrderNotFound
		}

		return Order{}, fmt.Errorf("Ошибка получения заказа: %w", err)
	}

	zones, err := r.getExclusionZones(ctx, order.OrderID)
	if err != nil {
		return Order{}, err
	}

	order.ExclusionZones = zones

	return order, nil
}

func (r *OrderRepository) getExclusionZones(ctx context.Context, orderID int64) ([][]GeoPoint, error) {
	rows, err := r.db.Query(ctx, `
		SELECT points
		FROM order_exclusions
		WHERE order_id = $1
		ORDER BY exclusion_id
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("Ошибка получения зон исключения: %w", err)
	}
	defer rows.Close()

	zones := make([][]GeoPoint, 0)

	for rows.Next() {
		var pointsJSON []byte

		if err := rows.Scan(&pointsJSON); err != nil {
			return nil, fmt.Errorf("Ошибка чтения зоны исключения: %w", err)
		}

		var zone []GeoPoint

		if err := json.Unmarshal(pointsJSON, &zone); err != nil {
			return nil, fmt.Errorf("Ошибка разбора зоны исключения: %w", err)
		}

		zones = append(zones, zone)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Ошибка чтения зон исключения: %w", err)
	}

	return zones, nil
}

func (r *OrderRepository) PublishOrder(ctx context.Context, orderID, clientID int64, isAdmin bool) error {
	query := `
		UPDATE orders
		SET status = $1
		WHERE order_id = $2
		  AND client_id = $3
		  AND status = $4
	`
	args := []any{StatusPublished, orderID, clientID, StatusProcessing}

	if isAdmin {
		query = `
			UPDATE orders
			SET status = $1
			WHERE order_id = $2
			  AND status = $3
		`
		args = []any{StatusPublished, orderID, StatusProcessing}
	}

	tag, err := r.db.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("Ошибка публикации заказа: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrOrderStatusConflict
	}

	return nil
}

func (r *OrderRepository) PayOrder(ctx context.Context, orderID, clientID int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE orders
		SET payment_status = $1
		WHERE order_id = $2
		  AND client_id = $3
		  AND status = $4
		  AND payment_status = $5
	`, PaymentPaid, orderID, clientID, StatusCompleted, PaymentUnpaid)
	if err != nil {
		return fmt.Errorf("Ошибка оплаты заказа: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrOrderStatusConflict
	}

	return nil
}

func (r *OrderRepository) AcceptOrder(ctx context.Context, orderID, masterID int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE orders
		SET master_id = $1,
		    status = $2
		WHERE order_id = $3
		  AND status = $4
		  AND master_id IS NULL
	`, masterID, StatusAccepted, orderID, StatusPublished)
	if err != nil {
		return fmt.Errorf("Ошибка принятия заказа: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrOrderStatusConflict
	}

	return nil
}

func (r *OrderRepository) StartOrder(ctx context.Context, orderID, masterID int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE orders
		SET status = $1
		WHERE order_id = $2
		  AND master_id = $3
		  AND status = $4
	`, StatusInProgress, orderID, masterID, StatusAccepted)
	if err != nil {
		return fmt.Errorf("Ошибка начала выполнения заказа: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrOrderStatusConflict
	}

	return nil
}

func (r *OrderRepository) CompleteOrder(ctx context.Context, orderID, masterID int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE orders
		SET status = $1
		WHERE order_id = $2
		  AND master_id = $3
		  AND status = $4
	`, StatusCompleted, orderID, masterID, StatusInProgress)
	if err != nil {
		return fmt.Errorf("Ошибка завершения заказа: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrOrderStatusConflict
	}

	return nil
}

func (r *OrderRepository) DeleteOrderByID(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM orders WHERE order_id = $1`, id)
	if err != nil {
		return fmt.Errorf("Ошибка удаления заказа: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrOrderNotFound
	}

	return nil
}

func PolygonAreaM2(points []GeoPoint) float64 {
	if len(points) < 3 {
		return 0
	}

	const earthRadius = 6378137.0

	var averageLatitude float64
	for _, point := range points {
		averageLatitude += point.Lat
	}
	averageLatitude = averageLatitude / float64(len(points)) * math.Pi / 180

	projected := make([][2]float64, len(points))

	for i, point := range points {
		projected[i] = [2]float64{
			earthRadius * point.Lng * math.Pi / 180 * math.Cos(averageLatitude),
			earthRadius * point.Lat * math.Pi / 180,
		}
	}

	var sum float64

	for i := range projected {
		first := projected[i]
		second := projected[(i+1)%len(projected)]
		sum += first[0]*second[1] - second[0]*first[1]
	}

	return math.Abs(sum) / 2
}
