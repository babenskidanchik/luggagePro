package repository

import (
	"context"
	"fmt"

	"github.com/babenskidanchik/luggage-platform/backend/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PaymentRepository struct {
	db *pgxpool.Pool
}

func NewPaymentRepository(db *pgxpool.Pool) *PaymentRepository {
	return &PaymentRepository{
		db: db,
	}
}

func (r *PaymentRepository) Create(
	ctx context.Context,
	payment *domain.Payment,
) (*domain.Payment, error) {
	const query = `
		INSERT INTO payments (
			booking_id,
			provider,
			provider_payment_id,
			amount_minor,
			currency,
			status,
			idempotency_key
		)
		VALUES (
			CAST($1 AS uuid),
			$2,
			NULLIF($3, ''),
			$4,
			$5,
			$6,
			$7
		)
		RETURNING
			CAST(id AS text),
			CAST(booking_id AS text),
			provider,
			COALESCE(provider_payment_id, ''),
			amount_minor,
			currency,
			status,
			idempotency_key,
			created_at,
			updated_at,
			paid_at,
			refunded_at
	`

	var result domain.Payment

	err := r.db.QueryRow(
		ctx,
		query,
		payment.BookingID,
		payment.Provider,
		payment.ProviderPaymentID,
		payment.AmountMinor,
		payment.Currency,
		payment.Status,
		payment.IdempotencyKey,
	).Scan(
		&result.ID,
		&result.BookingID,
		&result.Provider,
		&result.ProviderPaymentID,
		&result.AmountMinor,
		&result.Currency,
		&result.Status,
		&result.IdempotencyKey,
		&result.CreatedAt,
		&result.UpdatedAt,
		&result.PaidAt,
		&result.RefundedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}

	return &result, nil
}

func (r *PaymentRepository) GetByIdempotencyKey(
	ctx context.Context,
	idempotencyKey string,
) (*domain.Payment, error) {
	const query = `
		SELECT
			CAST(id AS text),
			CAST(booking_id AS text),
			provider,
			COALESCE(provider_payment_id, ''),
			amount_minor,
			currency,
			status,
			idempotency_key,
			created_at,
			updated_at,
			paid_at,
			refunded_at
		FROM payments
		WHERE idempotency_key = $1
	`

	var result domain.Payment

	err := r.db.QueryRow(
		ctx,
		query,
		idempotencyKey,
	).Scan(
		&result.ID,
		&result.BookingID,
		&result.Provider,
		&result.ProviderPaymentID,
		&result.AmountMinor,
		&result.Currency,
		&result.Status,
		&result.IdempotencyKey,
		&result.CreatedAt,
		&result.UpdatedAt,
		&result.PaidAt,
		&result.RefundedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}

		return nil, fmt.Errorf("get payment by idempotency key: %w", err)
	}

	return &result, nil
}

func (r *PaymentRepository) MarkAsPaid(
	ctx context.Context,
	provider string,
	providerPaymentID string,
) (*domain.Payment, error) {
	const query = `
		UPDATE payments
		SET
			status = 'paid',
			paid_at = COALESCE(paid_at, NOW()),
			updated_at = NOW()
		WHERE provider = $1
			AND provider_payment_id = $2
			AND status = 'pending'
		RETURNING 
			CAST(id AS text),
			CAST(booking_id AS text),
			provider,
			COALESCE(provider_payment_id, ''),
			amount_minor,
			currency,
			status,
			idempotency_key,
			created_at,
			updated_at,
			paid_at,
			refunded_at
	`

	var result domain.Payment

	err := r.db.QueryRow(
		ctx,
		query,
		provider,
		providerPaymentID,
	).Scan(
		&result.ID,
		&result.BookingID,
		&result.Provider,
		&result.ProviderPaymentID,
		&result.AmountMinor,
		&result.Currency,
		&result.Status,
		&result.IdempotencyKey,
		&result.CreatedAt,
		&result.UpdatedAt,
		&result.PaidAt,
		&result.RefundedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}

		return nil, fmt.Errorf("mark payment as paid: %w", err)
	}

	return &result, nil
}
