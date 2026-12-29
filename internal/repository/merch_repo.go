package repository

import (
	"context"

	"github.com/Aduragbemee/core-api/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MerchRepository struct {
	pool *pgxpool.Pool
}

func NewMerchRepository(pool *pgxpool.Pool) *MerchRepository {
	return &MerchRepository{pool: pool}
}

func (r *MerchRepository) ListProducts(ctx context.Context, activeOnly bool, category string, p domain.PageParams) ([]domain.Product, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM products
		WHERE ($1::bool = FALSE OR is_active = TRUE)
		  AND ($2::text = '' OR category = $2)
	`, activeOnly, category).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, title, description, category, price_cents, currency, inventory_count,
		       images, variants, is_featured, is_active, created_at, updated_at
		FROM products
		WHERE ($1::bool = FALSE OR is_active = TRUE)
		  AND ($2::text = '' OR category = $2)
		ORDER BY is_featured DESC, created_at DESC
		LIMIT $3 OFFSET $4
	`, activeOnly, category, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Product, 0)
	for rows.Next() {
		var pr domain.Product
		if err := rows.Scan(
			&pr.ID, &pr.Slug, &pr.Title, &pr.Description, &pr.Category, &pr.PriceCents, &pr.Currency,
			&pr.InventoryCount, &pr.Images, &pr.Variants, &pr.IsFeatured, &pr.IsActive,
			&pr.CreatedAt, &pr.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, pr)
	}
	return items, total, nil
}

func (r *MerchRepository) GetProduct(ctx context.Context, identifier string, activeOnly bool) (*domain.Product, error) {
	pr := &domain.Product{}
	err := r.pool.QueryRow(ctx, `
		SELECT id, slug, title, description, category, price_cents, currency, inventory_count,
		       images, variants, is_featured, is_active, created_at, updated_at
		FROM products
		WHERE (slug = $1 OR id::text = $1)
		  AND ($2::bool = FALSE OR is_active = TRUE)
	`, identifier, activeOnly).Scan(
		&pr.ID, &pr.Slug, &pr.Title, &pr.Description, &pr.Category, &pr.PriceCents, &pr.Currency,
		&pr.InventoryCount, &pr.Images, &pr.Variants, &pr.IsFeatured, &pr.IsActive,
		&pr.CreatedAt, &pr.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return pr, nil
}

func (r *MerchRepository) CreateProduct(ctx context.Context, pr *domain.Product) error {
	if pr.Currency == "" {
		pr.Currency = "USD"
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO products (slug, title, description, category, price_cents, currency, inventory_count, images, variants, is_featured, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, created_at, updated_at
	`, pr.Slug, pr.Title, pr.Description, pr.Category, pr.PriceCents, pr.Currency, pr.InventoryCount,
		defaultJSON(pr.Images, "[]"), defaultJSON(pr.Variants, "[]"), pr.IsFeatured, pr.IsActive,
	).Scan(&pr.ID, &pr.CreatedAt, &pr.UpdatedAt)
	return mapPGError(err)
}

func (r *MerchRepository) UpdateProduct(ctx context.Context, pr *domain.Product) error {
	err := r.pool.QueryRow(ctx, `
		UPDATE products
		SET slug = $2, title = $3, description = $4, category = $5, price_cents = $6, currency = $7,
		    inventory_count = $8, images = $9, variants = $10, is_featured = $11, is_active = $12
		WHERE id = $1
		RETURNING updated_at
	`, pr.ID, pr.Slug, pr.Title, pr.Description, pr.Category, pr.PriceCents, pr.Currency, pr.InventoryCount,
		defaultJSON(pr.Images, "[]"), defaultJSON(pr.Variants, "[]"), pr.IsFeatured, pr.IsActive,
	).Scan(&pr.UpdatedAt)
	return mapPGError(err)
}

func (r *MerchRepository) DeleteProduct(ctx context.Context, id uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// CreateOrderTx atomically validates stock, decrements inventory, and inserts order + order_items.
func (r *MerchRepository) CreateOrderTx(ctx context.Context, order *domain.Order, requestedItems []OrderItemInput) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var subtotal int64
	resolvedItems := make([]domain.OrderItem, 0, len(requestedItems))

	for _, item := range requestedItems {
		var title string
		var priceCents int64
		var stock int
		err := tx.QueryRow(ctx, `
			SELECT title, price_cents, inventory_count
			FROM products
			WHERE id = $1 AND is_active = TRUE
			FOR UPDATE
		`, item.ProductID).Scan(&title, &priceCents, &stock)
		if err != nil {
			return mapPGError(err)
		}
		if stock < item.Quantity {
			return domain.ErrInsufficientStock
		}

		if _, err := tx.Exec(ctx, `
			UPDATE products SET inventory_count = inventory_count - $2 WHERE id = $1
		`, item.ProductID, item.Quantity); err != nil {
			return mapPGError(err)
		}

		subtotal += priceCents * int64(item.Quantity)
		pid := item.ProductID
		resolvedItems = append(resolvedItems, domain.OrderItem{
			ProductID:      &pid,
			ProductTitle:   title,
			VariantLabel:   item.VariantLabel,
			Quantity:       item.Quantity,
			UnitPriceCents: priceCents,
		})
	}

	order.SubtotalCents = subtotal
	order.TotalCents = subtotal + order.ShippingCents
	if order.Currency == "" {
		order.Currency = "USD"
	}
	if order.Status == "" {
		order.Status = "pending"
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO orders (order_number, customer_email, customer_name, shipping_address, subtotal_cents, shipping_cents, total_cents, currency, payment_provider, payment_intent_id, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, created_at, updated_at
	`, order.OrderNumber, order.CustomerEmail, order.CustomerName, defaultJSON(order.ShippingAddress, "{}"),
		order.SubtotalCents, order.ShippingCents, order.TotalCents, order.Currency,
		order.PaymentProvider, order.PaymentIntentID, order.Status,
	).Scan(&order.ID, &order.CreatedAt, &order.UpdatedAt)
	if err != nil {
		return mapPGError(err)
	}

	for i := range resolvedItems {
		resolvedItems[i].OrderID = order.ID
		err = tx.QueryRow(ctx, `
			INSERT INTO order_items (order_id, product_id, product_title, variant_label, quantity, unit_price_cents)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, created_at
		`, resolvedItems[i].OrderID, resolvedItems[i].ProductID, resolvedItems[i].ProductTitle,
			resolvedItems[i].VariantLabel, resolvedItems[i].Quantity, resolvedItems[i].UnitPriceCents,
		).Scan(&resolvedItems[i].ID, &resolvedItems[i].CreatedAt)
		if err != nil {
			return mapPGError(err)
		}
	}
	order.Items = resolvedItems

	return tx.Commit(ctx)
}

type OrderItemInput struct {
	ProductID    uuid.UUID `json:"product_id"`
	VariantLabel string    `json:"variant_label"`
	Quantity     int       `json:"quantity"`
}

func (r *MerchRepository) ListOrders(ctx context.Context, status string, p domain.PageParams) ([]domain.Order, int64, error) {
	var total int64
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM orders WHERE ($1::text = '' OR status = $1)
	`, status).Scan(&total)
	if err != nil {
		return nil, 0, mapPGError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, order_number, customer_email, customer_name, shipping_address, subtotal_cents,
		       shipping_cents, total_cents, currency, payment_provider, payment_intent_id,
		       tracking_number, status, created_at, updated_at
		FROM orders
		WHERE ($1::text = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, status, p.Limit, p.Offset())
	if err != nil {
		return nil, 0, mapPGError(err)
	}
	defer rows.Close()

	items := make([]domain.Order, 0)
	for rows.Next() {
		var o domain.Order
		if err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.CustomerEmail, &o.CustomerName, &o.ShippingAddress,
			&o.SubtotalCents, &o.ShippingCents, &o.TotalCents, &o.Currency, &o.PaymentProvider,
			&o.PaymentIntentID, &o.TrackingNumber, &o.Status, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, o)
	}
	return items, total, nil
}

func (r *MerchRepository) UpdateOrderStatus(ctx context.Context, id uuid.UUID, status, trackingNumber string) (*domain.Order, error) {
	o := &domain.Order{}
	err := r.pool.QueryRow(ctx, `
		UPDATE orders
		SET status = COALESCE(NULLIF($2, ''), status),
		    tracking_number = COALESCE(NULLIF($3, ''), tracking_number)
		WHERE id = $1
		RETURNING id, order_number, customer_email, customer_name, shipping_address, subtotal_cents,
		          shipping_cents, total_cents, currency, payment_provider, payment_intent_id,
		          tracking_number, status, created_at, updated_at
	`, id, status, trackingNumber).Scan(
		&o.ID, &o.OrderNumber, &o.CustomerEmail, &o.CustomerName, &o.ShippingAddress,
		&o.SubtotalCents, &o.ShippingCents, &o.TotalCents, &o.Currency, &o.PaymentProvider,
		&o.PaymentIntentID, &o.TrackingNumber, &o.Status, &o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		return nil, mapPGError(err)
	}
	return o, nil
}

func (r *MerchRepository) UpdateOrderStatusByPaymentIntent(ctx context.Context, paymentIntentID, status string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE orders SET status = $2 WHERE payment_intent_id = $1
	`, paymentIntentID, status)
	if err != nil {
		return mapPGError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
