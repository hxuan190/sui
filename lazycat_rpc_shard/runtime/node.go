package main

import (
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/hxuan190/guppy_rpc/nats"
	"github.com/hxuan190/guppy_rpc/node_services"
	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Warn().Msg(".env file not found, using environment variables")
	}

	nodeID := os.Getenv("NODE_ID")
	if nodeID == "" {
		nodeID = "unknown"
	}
	log.Info().Msgf("NODE %s STARTING", nodeID)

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

	storagePath := os.Getenv("STORAGE_LOCATION")
	if storagePath == "" {
		storagePath = "./data/node_" + nodeID
		log.Warn().Str("path", storagePath).Msg("STORAGE_LOCATION not set, using default")
	}

	grpcNodeAddress := os.Getenv("GRPC_NODE_ADDRESS")
	if grpcNodeAddress == "" {
		grpcNodeAddress = ":9000"
		log.Warn().Str("address", grpcNodeAddress).Msg("GRPC_NODE_ADDRESS not set, using default")
	}

	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = "nats://localhost:4222"
		log.Warn().Str("url", natsURL).Msg("NATS_URL not set, using default")
	}

	nodeIDNum := parseNodeID(nodeID)
	prefixStart, prefixEnd := calculatePrefixRange(nodeIDNum)

	log.Info().Msg("Initializing services...")

	pebbleConfig := node_services.DefaultPebbleConfig(storagePath + "/state")
	pebbleSvc := node_services.NewPebbleService(pebbleConfig)

	indexSvc := node_services.NewTypeIndexService(storagePath + "/index")

	txStore, err := node_services.NewTransactionStore(storagePath+"/transactions", 1000, 100*1024*1024)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to create TransactionStore, transactions will not be cached")
		txStore = nil
	}

	holderSvc := node_services.NewHolderIndexService(storagePath + "/holders")

	backendSvc := node_services.NewBackendService(pebbleSvc, indexSvc, txStore, holderSvc, grpcNodeAddress)

	var natsClient *nats.Client
	var ingestSvc *node_services.IngestService

	enableIngest := "true"
	if enableIngest == "true" {
		log.Info().Str("nats_url", natsURL).Msg("NATS ingestion enabled")

		var err error
		natsClient, err = nats.NewClient(&nats.ClientOptions{
			URL: natsURL,
		})
		if err != nil {
			log.Warn().Err(err).Msg("Failed to connect to NATS, ingestion disabled")
		} else {
			// Ensure the SUI_OBJECTS stream exists before creating consumers.
			// The stream must exist for consumers to subscribe to it.
			// This is idempotent - if the stream already exists, we just log and continue.
			if !natsClient.StreamExists("SUI_OBJECTS") {
				log.Info().Msg("Creating SUI_OBJECTS stream...")
				_, err = natsClient.CreateSuiObjectsStream()
				if err != nil {
					log.Warn().Err(err).Msg("Failed to create SUI_OBJECTS stream, ingestion disabled")
					natsClient.Close()
					natsClient = nil
				} else {
					log.Info().Msg("SUI_OBJECTS stream created successfully")
				}
			} else {
				log.Info().Msg("SUI_OBJECTS stream already exists")
			}

			if natsClient != nil {
				ingestCfg := &node_services.IngestConfig{
					NodeID:      nodeIDNum,
					PrefixStart: prefixStart,
					PrefixEnd:   prefixEnd,
				}
				ingestSvc = node_services.NewIngestService(natsClient, pebbleSvc, indexSvc, txStore, ingestCfg)
			}
		}
	} else {
		log.Info().Msg("NATS ingestion disabled (set ENABLE_INGEST=true to enable)")
	}

	log.Info().Msg("Starting PebbleService...")
	if err := pebbleSvc.Start(); err != nil {
		log.Fatal().Err(err).Msg("Failed to start PebbleService")
		return
	}

	log.Info().Msg("Starting TypeIndexService...")
	if err := indexSvc.Start(); err != nil {
		log.Fatal().Err(err).Msg("Failed to start TypeIndexService")
		pebbleSvc.Shutdown()
		return
	}

	log.Info().Msg("Starting HolderIndexService...")
	if err := holderSvc.Start(); err != nil {
		log.Fatal().Err(err).Msg("Failed to start HolderIndexService")
		indexSvc.Shutdown()
		pebbleSvc.Shutdown()
		return
	}

	log.Info().Msg("Starting BackendService...")
	if err := backendSvc.Start(); err != nil {
		log.Fatal().Err(err).Msg("Failed to start BackendService")
		holderSvc.Shutdown()
		indexSvc.Shutdown()
		pebbleSvc.Shutdown()
		return
	}

	if ingestSvc != nil {
		log.Info().Msg("Starting IngestService...")
		if err := ingestSvc.Start(); err != nil {
			log.Error().Err(err).Msg("Failed to start IngestService, continuing without ingestion")
		}
	}

	log.Info().Msg("All services started successfully")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	<-sigChan
	log.Info().Msg("Shutdown signal received")

	if ingestSvc != nil {
		log.Info().Msg("Shutting down IngestService...")
		if err := ingestSvc.Shutdown(); err != nil {
			log.Error().Err(err).Msg("Error shutting down IngestService")
		}
	}

	log.Info().Msg("Shutting down BackendService...")
	if err := backendSvc.Shutdown(); err != nil {
		log.Error().Err(err).Msg("Error shutting down BackendService")
	}

	log.Info().Msg("Shutting down HolderIndexService...")
	if err := holderSvc.Shutdown(); err != nil {
		log.Error().Err(err).Msg("Error shutting down HolderIndexService")
	}

	log.Info().Msg("Shutting down TypeIndexService...")
	if err := indexSvc.Shutdown(); err != nil {
		log.Error().Err(err).Msg("Error shutting down TypeIndexService")
	}

	log.Info().Msg("Shutting down PebbleService...")
	if err := pebbleSvc.Shutdown(); err != nil {
		log.Error().Err(err).Msg("Error shutting down PebbleService")
	}

	if natsClient != nil {
		log.Info().Msg("Closing NATS connection...")
		natsClient.Close()
	}

	log.Info().Msg("Node shutdown complete")
}

func parseNodeID(nodeID string) uint8 {
	if nodeID == "unknown" || nodeID == "" {
		return 0
	}

	id, err := strconv.ParseUint(nodeID, 10, 8)
	if err != nil {
		log.Warn().Str("node_id", nodeID).Msg("Invalid NODE_ID, using 0")
		return 0
	}

	return uint8(id)
}

func calculatePrefixRange(nodeID uint8) (uint8, uint8) {
	const totalNodes = 4
	const prefixesPerNode = 256 / totalNodes

	if nodeID == 0 || nodeID > totalNodes {
		log.Warn().Uint8("node_id", nodeID).Msg("Invalid node ID, using full range")
		return 0, 255
	}

	start := (nodeID - 1) * prefixesPerNode
	end := start + prefixesPerNode - 1

	log.Info().
		Uint8("node_id", nodeID).
		Uint8("prefix_start", start).
		Uint8("prefix_end", end).
		Msg("Calculated prefix range")

	return start, end
}
