package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/babenskidanchik/luggage-platform/backend/internal/auth"
	"github.com/babenskidanchik/luggage-platform/backend/internal/booking"
	"github.com/babenskidanchik/luggage-platform/backend/internal/config"
	"github.com/babenskidanchik/luggage-platform/backend/internal/database"
	"github.com/babenskidanchik/luggage-platform/backend/internal/httpapi"
	"github.com/babenskidanchik/luggage-platform/backend/internal/httpapi/handlers"
	"github.com/babenskidanchik/luggage-platform/backend/internal/migrate"
	"github.com/babenskidanchik/luggage-platform/backend/internal/otpdelivery"
	"github.com/babenskidanchik/luggage-platform/backend/internal/pii"
	"github.com/babenskidanchik/luggage-platform/backend/internal/repository"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	db, err := database.NewPostgresPool(
		ctx,
		cfg.DatabaseURL,
	)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer db.Close()

	phoneProtector, err := pii.NewPhoneProtector(
		cfg.PhoneEncryptionKey,
		cfg.PhoneLookupSecret,
	)
	if err != nil {
		log.Fatalf(
			"create phone protector: %v",
			err,
		)
	}

	migrationCtx, migrationCancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer migrationCancel()

	if err := migrate.Run(migrationCtx, db); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	userRepository :=
		repository.NewUserRepository(db, phoneProtector)

	sessionRepository :=
		repository.NewSessionRepository(db)

	verificationRepostiory :=
		repository.NewPhoneVerificationRepository(db, phoneProtector)

	bookingRepository := repository.NewBookingRepository(db)

	expirationWorker := booking.NewExpirationWorker(
		bookingRepository,
	)

	appCtx, stopApp := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stopApp()

	go expirationWorker.Run(appCtx)

	authService := auth.NewService(
		sessionRepository,
		userRepository,
	)

	otpSender := otpdelivery.NewDevSender(
		cfg.DevOTPPath,
	)

	otpService := auth.NewOTPService(
		verificationRepostiory,
		userRepository,
		authService,
		otpSender,
		[]byte(cfg.OTPHMACSecret),
	)

	otpHandler := handlers.NewOTPHandler(
		otpService,
		cfg.SecureCookies,
	)

	router := httpapi.NewRouter(
		db,
		otpHandler,
		phoneProtector,
		cfg.AllowedOrigins,
		cfg.SecureCookies,
		cfg.Environment,
	)

	server := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: router,
	}

	serverErrors := make(chan error, 1)

	go func() {
		log.Printf("API listening on port %s", cfg.Port)

		if err := server.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	select {
	case <-appCtx.Done():
		log.Println("shutting down application")

		shutdownCtx, shutdownCancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer shutdownCancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP server shutdown: %v", err)

			if closeErr := server.Close(); closeErr != nil {
				log.Printf("HTTP server close: %v", closeErr)
			}
		}

	case err := <-serverErrors:
		stopApp()
		log.Fatalf("run HTTP server: %v", err)
	}
}
