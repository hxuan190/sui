package services

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/alphabatem/common/context"
	"github.com/bytedance/sonic"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/hxuan190/guppy_rpc/models"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
)

type HttpService struct {
	context.DefaultService
	app          *fiber.App
	port         string
	apiKeySvc    *ApiKeyService
	syncSvc      *SyncService
	dealerSvc    *DealerService
	bandwidthSvc *BandwidthService
	healthSvc    *HealthService
	metricsSvc   *MetricsService
	holderAggSvc *HolderAggregationService
}

const HTTP_SVC = "http_svc"

func (svc *HttpService) Id() string {
	return HTTP_SVC
}

func (svc *HttpService) Configure(ctx *context.Context) error {
	svc.port = os.Getenv("HTTP_PORT_RPC")
	if svc.port == "" {
		svc.port = "8080"
	}

	return svc.DefaultService.Configure(ctx)
}

func (svc *HttpService) Start() error {
	svc.apiKeySvc = svc.Service(API_KEY_SVC).(*ApiKeyService)
	svc.syncSvc = svc.Service(SYNC_SVC).(*SyncService)
	svc.dealerSvc = svc.Service(DEALER_SVC).(*DealerService)
	svc.bandwidthSvc = svc.Service(BANDWIDTH_SVC).(*BandwidthService)
	svc.healthSvc = svc.Service(HEALTH_SERVICE_SVC).(*HealthService)
	svc.metricsSvc = svc.Service(METRICS_SERVICE_SVC).(*MetricsService)

	// Initialize holder aggregation service
	svc.holderAggSvc = NewHolderAggregationService(svc.dealerSvc)

	config := fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			return svc.HandleError(c, err)
		},
		JSONEncoder: sonic.Marshal,
		JSONDecoder: sonic.Unmarshal,
	}

	svc.app = fiber.New(config)

	svc.app.Use(recover.New())

	if os.Getenv("LOG_LEVEL") == "TRACE" {
		svc.app.Use(logger.New())
	}

	svc.apiKeySvc.SetMustAuth(true)

	svc.app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Length, Content-Type, Authorization",
	}))

	svc.RegisterCheckpointRoutes()

	svc.app.Post("/admin/6f39938d-f8a8-4191-9f78-8263f7d3554c/api_keys", svc.createAPIKey)
	svc.app.Put("/admin/6f39938d-f8a8-4191-9f78-8263f7d3554c/api_keys", svc.updateAPIKey)

	svc.app.Post("/internal/sync/api_keys", svc.syncAPIKey)
	svc.app.Delete("/internal/sync/api_keys/:key", svc.deleteAPIKey)
	svc.app.Get("/internal/bandwidth/stats", svc.getBandwidthStats)
	svc.app.Get("/internal/dealer/status", svc.getShardStatus)
	svc.app.Get("/internal/cache/stats", svc.getCacheStats)
	svc.app.Get("/health", svc.getHealth)
	svc.app.Get("/health/:service", svc.getServiceHealth)
	svc.app.Get("/metrics", svc.getMetrics)
	svc.app.Get("/metrics/:service", svc.getServiceMetrics)
	svc.app.Get("/metrics/cache", svc.getCacheMetrics)
	svc.app.Get("/metrics/holder", svc.getHolderMetrics)

	// Holder query endpoints
	svc.app.Get("/api/v1/holders/:address/balance/:coinType", svc.getHolderBalance)
	svc.app.Get("/api/v1/holders/top/:coinType", svc.getTopHolders)
	svc.app.Get("/api/v1/coins/:coinType/stats", svc.getCoinStats)

	svc.app.Use(func(c *fiber.Ctx) error {
		return svc.HandleError(c, errors.New("page not found"))
	})

	log.Info().Msgf("HTTP Listening on port: %s", svc.port)
	return svc.app.Listen(fmt.Sprintf(":%s", svc.port))
}

func (svc *HttpService) Shutdown() {
	if svc.app != nil {
		svc.app.Shutdown()
	}
}

func (svc *HttpService) getCacheStats(c *fiber.Ctx) error {
	stats := make(map[string]interface{})

	if svc.dealerSvc != nil {
		stats["dealer"] = map[string]interface{}{
			"message": "Cache stats from shard nodes",
			"note":    "Query individual shards via /internal/cache/stats on shard nodes",
		}
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    stats,
	})
}

func (svc *HttpService) getCacheMetrics(c *fiber.Ctx) error {
	metrics := make(map[string]interface{})

	if svc.metricsSvc != nil {
		allMetrics := svc.metricsSvc.GetAllMetrics()

		cacheMetrics := make(map[string]interface{})
		for key, value := range allMetrics {
			if strings.Contains(key, "cache") {
				cacheMetrics[key] = value
			}
		}

		metrics["cache"] = cacheMetrics
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    metrics,
	})
}

func (svc *HttpService) getHolderMetrics(c *fiber.Ctx) error {
	metrics := make(map[string]interface{})

	if svc.metricsSvc != nil {
		allMetrics := svc.metricsSvc.GetAllMetrics()

		holderMetrics := make(map[string]interface{})
		for key, value := range allMetrics {
			if strings.Contains(key, "holder") || strings.Contains(key, "index") {
				holderMetrics[key] = value
			}
		}

		metrics["holder"] = holderMetrics
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    metrics,
	})
}

func (svc *HttpService) createAPIKey(c *fiber.Ctx) error {
	if !svc.isAdmin(c) {
		return utils.NewUnauthorizedError(nil, "Unauthorized")
	}

	var req ApiKeyRequest
	err := c.BodyParser(&req)
	if err != nil {
		return svc.HandleError(c, err)
	}

	if req.Plan == "" {
		return svc.HandleError(c, utils.NewBadRequestError(nil, "plan is required"))
	}

	if !isValidPlan(req.Plan) {
		return svc.HandleError(c, utils.NewBadRequestError(nil, "invalid plan type"))
	}

	_, err = svc.apiKeySvc.Show(req.Key)
	if err == nil {
		return utils.ResponseOK(c, true)
	}

	err = svc.apiKeySvc.Create(&req)
	if err != nil {
		return svc.HandleError(c, err)
	}
	return utils.ResponseOK(c, true)
}

func (svc *HttpService) updateAPIKey(c *fiber.Ctx) error {
	if !svc.isAdmin(c) {
		return utils.NewUnauthorizedError(nil, "Unauthorized")
	}

	var req ApiKeyRequest
	err := c.BodyParser(&req)
	if err != nil {
		return svc.HandleError(c, err)
	}

	err = svc.apiKeySvc.Update(req)
	if err != nil {
		return svc.HandleError(c, err)
	}
	return utils.ResponseOK(c, true)
}

func (svc *HttpService) HandleError(c *fiber.Ctx, err error) error {
	if err == nil {
		return nil
	}

	if appErr, ok := utils.GetAppError(err); ok {
		return utils.ResponseJSON(c, appErr.StatusCode, appErr.Message, appErr.Data)
	}

	return utils.ResponseInternalError(c, err)
}

func (svc *HttpService) isAdmin(c *fiber.Ctx) bool {
	adminKey := strings.ReplaceAll(c.Get("Authorization"), "Bearer ", "")
	return adminKey == os.Getenv("INTERNAL_API_KEY")
}

func (svc *HttpService) syncAPIKey(c *fiber.Ctx) error {
	if !svc.isAdmin(c) {
		return utils.NewUnauthorizedError(nil, "Unauthorized")
	}

	var req SyncAPIKeyRequest
	err := c.BodyParser(&req)
	if err != nil {
		return svc.HandleError(c, utils.NewBadRequestError(err, err.Error()))
	}

	if req.Key == "" {
		return svc.HandleError(c, utils.NewBadRequestError(nil, "key is required"))
	}

	if req.Plan == "" {
		return svc.HandleError(c, utils.NewBadRequestError(nil, "plan is required"))
	}

	if !isValidPlan(req.Plan) {
		return svc.HandleError(c, utils.NewBadRequestError(nil, "invalid plan type"))
	}

	err = svc.syncSvc.SyncAPIKey(&req)
	if err != nil {
		return svc.HandleError(c, err)
	}

	return utils.ResponseOK(c, fiber.Map{"synced": true})
}

func (svc *HttpService) deleteAPIKey(c *fiber.Ctx) error {
	if !svc.isAdmin(c) {
		return utils.NewUnauthorizedError(nil, "Unauthorized")
	}

	key := c.Params("key")
	if key == "" {
		return svc.HandleError(c, utils.NewBadRequestError(nil, "key is required"))
	}

	err := svc.syncSvc.DeleteAPIKey(key)
	if err != nil {
		return svc.HandleError(c, err)
	}

	return utils.ResponseOK(c, fiber.Map{"deleted": true})
}

func (svc *HttpService) getBandwidthStats(c *fiber.Ctx) error {
	if !svc.isAdmin(c) {
		return utils.NewUnauthorizedError(nil, "Unauthorized")
	}

	usage := svc.bandwidthSvc.GetCurrentUsage()
	return utils.ResponseOK(c, fiber.Map{
		"usage": usage,
	})
}

func (svc *HttpService) getShardStatus(c *fiber.Ctx) error {
	if !svc.isAdmin(c) {
		return utils.NewUnauthorizedError(nil, "Unauthorized")
	}

	status := svc.dealerSvc.GetShardStatus()
	return utils.ResponseOK(c, status)
}

func isValidPlan(plan string) bool {
	_, exists := models.PlanConfigs[models.PlanType(plan)]
	return exists
}

func (svc *HttpService) getHealth(c *fiber.Ctx) error {
	allHealth := svc.healthSvc.GetAllHealth()
	overallStatus := svc.healthSvc.GetOverallStatus()

	statusCode := fiber.StatusOK
	switch overallStatus {
	case "unhealthy":
		statusCode = fiber.StatusServiceUnavailable
	case "degraded":
		statusCode = fiber.StatusOK
	}

	return c.Status(statusCode).JSON(fiber.Map{
		"status":   overallStatus,
		"services": allHealth,
	})
}

func (svc *HttpService) getServiceHealth(c *fiber.Ctx) error {
	serviceName := c.Params("service")
	if serviceName == "" {
		return utils.ResponseBadRequest(c, "service name is required")
	}

	health := svc.healthSvc.GetHealth(serviceName)
	if health.Status == "unknown" {
		return utils.ResponseNotFound(c)
	}

	statusCode := fiber.StatusOK
	if health.Status == "unavailable" {
		statusCode = fiber.StatusServiceUnavailable
	}

	return c.Status(statusCode).JSON(health)
}

func (svc *HttpService) getMetrics(c *fiber.Ctx) error {
	snapshot := svc.metricsSvc.GetSnapshot()
	if snapshot == nil {
		svc.metricsSvc.captureSnapshot()
		snapshot = svc.metricsSvc.GetSnapshot()
	}

	return utils.ResponseOK(c, fiber.Map{
		"timestamp":        snapshot.Timestamp,
		"uptime":           snapshot.Uptime.String(),
		"total_requests":   snapshot.TotalRequests,
		"total_successes":  snapshot.TotalSuccesses,
		"total_errors":     snapshot.TotalErrors,
		"avg_latency_ms":   snapshot.AvgLatencyMs,
		"requests_per_sec": snapshot.RequestsPerSec,
		"error_rate":       snapshot.ErrorRate,
		"services":         snapshot.Services,
	})
}

func (svc *HttpService) getServiceMetrics(c *fiber.Ctx) error {
	serviceName := c.Params("service")
	if serviceName == "" {
		return utils.ResponseBadRequest(c, "service name is required")
	}

	metrics := svc.metricsSvc.GetMetrics(serviceName)
	if metrics == nil {
		return utils.ResponseNotFound(c)
	}

	return utils.ResponseOK(c, metrics)
}

// getHolderBalance handles GET /api/v1/holders/:address/balance/:coinType
func (svc *HttpService) getHolderBalance(c *fiber.Ctx) error {
	address := c.Params("address")
	coinType := c.Params("coinType")

	if address == "" {
		return utils.ResponseBadRequest(c, "address is required")
	}
	if coinType == "" {
		return utils.ResponseBadRequest(c, "coinType is required")
	}

	ctx := c.Context()
	balance, err := svc.holderAggSvc.AggregateHolderBalance(ctx, address, coinType)
	if err != nil {
		log.Error().Err(err).Str("address", address).Str("coinType", coinType).Msg("Failed to get holder balance")
		return utils.ResponseInternalError(c, err)
	}

	return utils.ResponseOK(c, fiber.Map{
		"address":      address,
		"coin_type":    coinType,
		"balance":      balance.TotalBalance,
		"coin_count":   balance.NumCoins,
		"last_updated": balance.LastUpdated,
	})
}

// getTopHolders handles GET /api/v1/holders/top/:coinType
func (svc *HttpService) getTopHolders(c *fiber.Ctx) error {
	coinType := c.Params("coinType")
	if coinType == "" {
		return utils.ResponseBadRequest(c, "coinType is required")
	}

	// Parse query parameters
	limit := c.QueryInt("limit", 100)
	if limit <= 0 || limit > 1000 {
		return utils.ResponseBadRequest(c, "limit must be between 1 and 1000")
	}

	ctx := c.Context()
	holders, err := svc.holderAggSvc.AggregateTopHolders(ctx, coinType, limit)
	if err != nil {
		log.Error().Err(err).Str("coinType", coinType).Msg("Failed to get top holders")
		return utils.ResponseInternalError(c, err)
	}

	// Convert to response format
	result := make([]fiber.Map, len(holders))
	for i, holder := range holders {
		result[i] = fiber.Map{
			"rank":       i + 1,
			"address":    holder.Owner,
			"balance":    holder.TotalBalance,
			"coin_count": holder.NumCoins,
		}
	}

	return utils.ResponseOK(c, fiber.Map{
		"coin_type": coinType,
		"limit":     limit,
		"count":     len(result),
		"holders":   result,
	})
}

// getCoinStats handles GET /api/v1/coins/:coinType/stats
func (svc *HttpService) getCoinStats(c *fiber.Ctx) error {
	coinType := c.Params("coinType")
	if coinType == "" {
		return utils.ResponseBadRequest(c, "coinType is required")
	}

	ctx := c.Context()
	stats, err := svc.holderAggSvc.AggregateCoinStats(ctx, coinType)
	if err != nil {
		log.Error().Err(err).Str("coinType", coinType).Msg("Failed to get coin stats")
		return utils.ResponseInternalError(c, err)
	}

	return utils.ResponseOK(c, fiber.Map{
		"coin_type":      coinType,
		"total_supply":   stats.TotalSupply,
		"unique_holders": stats.UniqueHolders,
		"last_updated":   stats.LastUpdated,
	})
}
