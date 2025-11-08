package main

import (
	"os"
	"strings"

	"github.com/alphabatem/common/context"
	"github.com/hxuan190/guppy_rpc/services"

	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Warn().Msg(".env file not found, using environment variables")
	}

	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	logLevel := strings.ToLower(os.Getenv("LOG_LEVEL"))
	switch logLevel {
	case "trace":
		log.Info().Str("level", logLevel).Msg("Setting Log Level")
		zerolog.SetGlobalLevel(zerolog.TraceLevel)
	case "debug":
		log.Info().Str("level", logLevel).Msg("Setting Log Level")
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	case "info":
		fallthrough
	default:
		log.Info().Str("level", logLevel).Msg("Setting Log Level")
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}

	log.Info().Msg("Initializing services...")

	ctx, err := context.NewCtx(
		&services.SQLiteService{},
		&services.ApiKeyService{},
		&services.BandwidthService{},
		&services.SyncService{},
		&services.CheckpointService{},
		&services.DealerService{},
		&services.LedgerService{},
		&services.StateService{},
		&services.TransactionExecutionService{},
		&services.SubscriptionService{},
		&services.MovePackageService{},
		&services.NameService{},
		&services.SignatureVerificationService{},
		&services.HealthService{},
		&services.MetricsService{},
		&services.SuiGRPCService{},
		&services.HttpService{},
	)

	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize context")
		return
	}

	log.Info().Msg("Starting services...")

	err = ctx.Run()
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to start services")
		return
	}
}
