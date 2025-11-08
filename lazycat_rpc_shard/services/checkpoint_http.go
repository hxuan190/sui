package services

import (
	"github.com/gofiber/fiber/v2"
	"github.com/hxuan190/guppy_rpc/utils"
)

func (svc *HttpService) RegisterCheckpointRoutes() {
	if svc.Service(CHECKPOINT_SVC) == nil {
		return
	}

	checkpoint := svc.app.Group("/checkpoint")
	checkpoint.Use(svc.apiKeySvc.RateLimitMiddleware())

	checkpoint.Get("/latest", svc.getLatestCheckpoint)
}

func (svc *HttpService) getLatestCheckpoint(c *fiber.Ctx) error {
	checkpointSvc := svc.Service(CHECKPOINT_SVC).(*CheckpointService)

	checkpoint, err := checkpointSvc.GetLatestCheckpoint(c.Context())
	if err != nil {
		return svc.HandleError(c, utils.NewInternalError(err, err.Error()))
	}

	return utils.ResponseOK(c, checkpoint)
}
