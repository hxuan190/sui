package models

import (
	"time"

	"gorm.io/gorm"
)

type PlanType string

const (
	PlanFree       PlanType = "free"
	PlanStarter    PlanType = "starter"
	PlanPro        PlanType = "pro"
	PlanBusiness   PlanType = "business"
	PlanEnterprise PlanType = "enterprise"
)

type PlanConfig struct {
	Name        PlanType
	RateLimit   int
	BandwidthGB int // Bandwidth limit in GB per month
}

var PlanConfigs = map[PlanType]PlanConfig{
	PlanFree: {
		Name:        PlanFree,
		RateLimit:   10,
		BandwidthGB: 10, // 10 GB per month
	},
	PlanStarter: {
		Name:        PlanStarter,
		RateLimit:   20,
		BandwidthGB: 100, // 100 GB per month
	},
	PlanPro: {
		Name:        PlanPro,
		RateLimit:   30,
		BandwidthGB: 500, // 500 GB per month
	},
	PlanBusiness: {
		Name:        PlanBusiness,
		RateLimit:   100,
		BandwidthGB: 6000, // 6 TB per month
	},
	PlanEnterprise: {
		Name:        PlanEnterprise,
		RateLimit:   200,
		BandwidthGB: 20000, // 20 TB per month
	},
}

func GetPlanConfig(plan PlanType) PlanConfig {
	if config, exists := PlanConfigs[plan]; exists {
		return config
	}
	return PlanConfigs[PlanFree]
}

type ApiKey struct {
	ID         uint           `json:"id" gorm:"primaryKey"`
	Key        string         `json:"key" gorm:"uniqueIndex;not null"`
	Name       string         `json:"name"`
	Plan       string         `json:"plan" gorm:"not null;default:'free'"`
	RateLimit  int            `json:"rate_limit" gorm:"not null;default:10"`
	Active     bool           `json:"active" gorm:"not null;default:true"`
	LastUsedAt *time.Time     `json:"last_used_at"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `json:"-" gorm:"index"`
}
