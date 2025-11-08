package services

import (
	"os"

	"github.com/alphabatem/common/context"
	"github.com/hxuan190/guppy_rpc/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type SQLiteService struct {
	context.DefaultService
	dbPath string
	db     *gorm.DB
}

const SQLITE_SVC = "sqlite_svc"

func (svc *SQLiteService) Id() string {
	return SQLITE_SVC
}

func (svc *SQLiteService) Configure(ctx *context.Context) error {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./api_key.db"
	}
	svc.dbPath = dbPath

	return svc.DefaultService.Configure(ctx)
}

func (svc *SQLiteService) Start() error {
	db, err := gorm.Open(sqlite.Open(svc.dbPath), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return err
	}

	if err := db.AutoMigrate(&models.ApiKey{}); err != nil {
		return err
	}

	svc.db = db

	return nil
}

func (svc *SQLiteService) DB() *gorm.DB {
	return svc.db
}
