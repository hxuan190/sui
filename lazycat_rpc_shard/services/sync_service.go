package services

import (
	"time"

	"github.com/alphabatem/common/context"
	"github.com/hxuan190/guppy_rpc/models"
	"github.com/hxuan190/guppy_rpc/utils"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"
)

const SYNC_SVC = "sync_svc"

type SyncService struct {
	context.DefaultService

	db        *SQLiteService
	apiKeySvc *ApiKeyService
}

func (svc *SyncService) Id() string {
	return SYNC_SVC
}

func (svc *SyncService) Configure(ctx *context.Context) error {
	return svc.DefaultService.Configure(ctx)
}

func (svc *SyncService) Start() error {
	svc.db = svc.Service(SQLITE_SVC).(*SQLiteService)
	svc.apiKeySvc = svc.Service(API_KEY_SVC).(*ApiKeyService)
	return nil
}

func (svc *SyncService) SyncAPIKey(req *SyncAPIKeyRequest) error {
	var apiKey models.ApiKey
	err := svc.db.DB().Where("key = ?", req.Key).First(&apiKey).Error

	if err == gorm.ErrRecordNotFound {
		return svc.createAPIKey(req)
	}

	if err != nil {
		return utils.NewInternalError(err, "Failed to fetch API key")
	}

	return svc.updateAPIKey(&apiKey, req)
}

func (svc *SyncService) createAPIKey(req *SyncAPIKeyRequest) error {
	planConfig := models.GetPlanConfig(models.PlanType(req.Plan))

	rateLimit := planConfig.RateLimit
	if req.RateLimit > 0 {
		rateLimit = req.RateLimit
	}

	apiKey := &models.ApiKey{
		Key:       req.Key,
		Name:      req.Name,
		Plan:      req.Plan,
		RateLimit: rateLimit,
		Active:    req.Active,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := svc.db.DB().Create(apiKey).Error; err != nil {
		return utils.NewInternalError(err, "Failed to create API key")
	}

	svc.apiKeySvc.cacheMu.Lock()
	if req.Active {
		svc.apiKeySvc.cache[req.Key] = apiKey
	}
	svc.apiKeySvc.cacheMu.Unlock()

	log.Info().Str("key", req.Key).Str("plan", req.Plan).Msg("API key synced (created)")
	return nil
}

func (svc *SyncService) updateAPIKey(apiKey *models.ApiKey, req *SyncAPIKeyRequest) error {
	planConfig := models.GetPlanConfig(models.PlanType(req.Plan))

	rateLimit := planConfig.RateLimit
	if req.RateLimit > 0 {
		rateLimit = req.RateLimit
	}

	updates := map[string]interface{}{
		"name":       req.Name,
		"plan":       req.Plan,
		"rate_limit": rateLimit,
		"active":     req.Active,
		"updated_at": time.Now(),
	}

	if err := svc.db.DB().Model(apiKey).Updates(updates).Error; err != nil {
		return utils.NewInternalError(err, "Failed to update API key")
	}

	svc.apiKeySvc.cacheMu.Lock()
	if req.Active {
		apiKey.Name = req.Name
		apiKey.Plan = req.Plan
		apiKey.RateLimit = rateLimit
		apiKey.Active = req.Active
		svc.apiKeySvc.cache[req.Key] = apiKey
	} else {
		delete(svc.apiKeySvc.cache, req.Key)
	}
	svc.apiKeySvc.cacheMu.Unlock()

	log.Info().Str("key", req.Key).Str("plan", req.Plan).Bool("active", req.Active).Msg("API key synced (updated)")
	return nil
}

func (svc *SyncService) DeleteAPIKey(key string) error {
	result := svc.db.DB().Where("key = ?", key).Delete(&models.ApiKey{})
	if result.Error != nil {
		return utils.NewInternalError(result.Error, "Failed to delete API key")
	}

	svc.apiKeySvc.cacheMu.Lock()
	delete(svc.apiKeySvc.cache, key)
	svc.apiKeySvc.cacheMu.Unlock()

	log.Info().Str("key", key).Msg("API key deleted via sync")
	return nil
}

type SyncAPIKeyRequest struct {
	Key       string `json:"key" validate:"required"`
	Name      string `json:"name"`
	Plan      string `json:"plan" validate:"required"`
	RateLimit int    `json:"rate_limit,omitempty"`
	Active    bool   `json:"active"`
}
