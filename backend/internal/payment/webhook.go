package payment

import (
	"context"
	"time"
)

type PaymentWebhookEvent struct {
	Provider          string
	ProviderPaymentID string
	Status            string
	AmountMinor       int64
	Currency          string
	OccurredAt        time.Time
}

type WebhookVerifier interface {
	Verify(
		ctx context.Context,
		payload []byte,
		signature string,
	) (*PaymentWebhookEvent, error)
}
