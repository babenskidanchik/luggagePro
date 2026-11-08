package booking

import (
	"context"
	"log"
	"time"
)

type BookingExpirationRepository interface {
	ExpirePending(ctx context.Context) (int64, error)
}

type ExpirationWorker struct {
	bookings BookingExpirationRepository
	interval time.Duration
}

func NewExpirationWorker(
	bookings BookingExpirationRepository,
) *ExpirationWorker {
	return &ExpirationWorker{
		bookings: bookings,
		interval: time.Minute,
	}
}

func (w *ExpirationWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	w.expire(ctx)

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			w.expire(ctx)
		}
	}
}

func (w *ExpirationWorker) expire(ctx context.Context) {
	count, err := w.bookings.ExpirePending(ctx)
	if err != nil {
		log.Printf("booking expiration worker: %v", err)
		return
	}

	if count > 0 {
		log.Printf("expired %d pending bookings", count)
	}
}
