package controller

import (
	"net/http"

	"github.com/carpick/hackathon-2026-12-12/app/alert/service"
	"github.com/gin-gonic/gin"
)

type Controller struct {
	svc *service.Service
}

func New(svc *service.Service) *Controller {
	return &Controller{svc: svc}
}

func (c *Controller) List(ctx *gin.Context) {
	userID := ctx.Param("user_id")
	since := ctx.Query("since")
	if since == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "since: query parameter is required"})
		return
	}
	alerts, err := c.svc.List(ctx.Request.Context(), userID, since)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"alerts": alerts})
}
