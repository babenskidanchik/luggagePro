package payment

import (
	"context"
	"errors"
	"strings"

	"github.com/babenskidanchik/luggage-platform/backend/internal/domain"
)

type PaymentRepository interface {
	Create(
		ctx context.Context,
		payment *domain.Payment,
	) (*domain.Payment, error)

	GetByIdempotencyKey(
		ctx context.Context,
		idempotencyKey string,
	) (*domain.Payment, error)

	GetByProviderPaymentID(
		ctx context.Context,
		provider string,
		providerPaymentID string,
	) (*domain.Payment, error)

	MarkAsPaid(
		ctx context.Context,
		provider string,
		providerPaymentID string,
	) (*domain.Payment, error)
}

type Service struct {
	payments PaymentRepository
	verifier WebhookVerifier
}

func NewService(payments PaymentRepository, verifier WebhookVerifier) *Service {
	return &Service{
		payments: payments,
		verifier: verifier,
	}
}

var ErrIdempotencyConflict = errors.New(
	"idempotency key already used for another payment",
)

func (s *Service) CreatePayment(
	ctx context.Context,
	bookingID string,
	provider string,
	amountMinor int64,
	currency string,
	idempotencyKey string,
) (*domain.Payment, error) {
	if bookingID == "" || provider == "" || idempotencyKey == "" {
		return nil, errors.New("missing required payment fields")
	}

	if amountMinor <= 0 {
		return nil, errors.New("payment amount must be positive")
	}

	currency = strings.ToUpper(currency)
	if len(currency) != 3 {
		return nil, errors.New("currency must contain 3 letters")
	}

	existing, err := s.payments.GetByIdempotencyKey(
		ctx,
		idempotencyKey,
	)
	if err != nil {
		return nil, err
	}

	if existing != nil {
		if existing.BookingID != bookingID ||
			existing.Provider != provider ||
			existing.AmountMinor != amountMinor ||
			existing.Currency != currency {
			return nil, ErrIdempotencyConflict
		}

		return existing, nil
	}

	payment := &domain.Payment{
		BookingID:      bookingID,
		Provider:       provider,
		AmountMinor:    amountMinor,
		Currency:       currency,
		Status:         domain.PaymentStatusPending,
		IdempotencyKey: idempotencyKey,
	}

	return s.payments.Create(ctx, payment)
}

var ErrPaymentNotFound = errors.New("payment not found")

func (s *Service) GetPaymentByProviderID(
	ctx context.Context,
	provider string,
	providerPaymentID string,
) (*domain.Payment, error) {
	if provider == "" || providerPaymentID == "" {
		return nil, errors.New("provider and provider payment ID are required")
	}

	payment, err := s.payments.GetByProviderPaymentID(
		ctx,
		provider,
		providerPaymentID,
	)
	if err != nil {
		return nil, err
	}

	if payment == nil {
		return nil, ErrPaymentNotFound
	}

	return payment, nil
}

var ErrInvalidWebhook = errors.New("invalid payment webhook")

func (s *Service) ValidateWebhook(
	ctx context.Context,
	payload []byte,
	signature string,
) (*domain.Payment, *PaymentWebhookEvent, error) {
	event, err := s.verifier.Verify(ctx, payload, signature)
	if err != nil {
		return nil, nil, err
	}

	if event == nil ||
		event.Status != "paid" ||
		event.Provider == "" ||
		event.ProviderPaymentID == "" ||
		event.AmountMinor <= 0 ||
		len(event.Currency) != 3 {
		return nil, nil, ErrInvalidWebhook
	}

	payment, err := s.GetPaymentByProviderID(
		ctx,
		event.Provider,
		event.ProviderPaymentID,
	)
	if err != nil {
		return nil, nil, err
	}

	if payment.AmountMinor != event.AmountMinor ||
		payment.Currency != strings.ToUpper(event.Currency) {
		return nil, nil, ErrInvalidWebhook
	}

	return payment, event, nil
}
