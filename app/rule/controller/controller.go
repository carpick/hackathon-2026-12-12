package controller

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	"github.com/carpick/hackathon-2026-12-12/app/rule/service"
	"github.com/carpick/hackathon-2026-12-12/app/stream"
	"github.com/gin-gonic/gin"
)

type Controller struct {
	log    *slog.Logger
	svc    *service.Service
	stream *stream.Service
	repo   *repository.Repository
}

func New(log *slog.Logger, svc *service.Service, repo *repository.Repository, streamSvc *stream.Service) *Controller {
	return &Controller{log: log, svc: svc, repo: repo, stream: streamSvc}
}

func (c *Controller) Create(ctx *gin.Context) {
	userID := ctx.Param("user_id")
	body, ok := readBody(ctx, maxRuleBody)
	if !ok {
		return
	}
	ruleID, err := c.svc.Create(ctx.Request.Context(), userID, body)
	if err != nil {
		if service.IsValidation(err) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.log.Error("create rule", "err", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if c.stream != nil && c.repo != nil {
		if err := c.indexCreated(ctx, ruleID); err != nil {
			// The rule is not live: remove it so a client retry cannot create a duplicate.
			c.log.Error("stream index: on create", "err", err, "rule_id", ruleID)
			if derr := c.repo.DeleteByID(context.Background(), ruleID); derr != nil {
				c.log.Error("stream index: rollback created rule", "err", derr, "rule_id", ruleID)
			}
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
	}
	ctx.JSON(http.StatusCreated, gin.H{"rule_id": ruleID})
}

func (c *Controller) indexCreated(ctx *gin.Context, ruleID string) error {
	rule, err := c.repo.GetByID(ctx.Request.Context(), ruleID)
	if err != nil {
		return err
	}
	return c.stream.OnRuleCreated(ctx.Request.Context(), rule)
}

func (c *Controller) List(ctx *gin.Context) {
	userID := ctx.Param("user_id")
	rules, err := c.svc.List(ctx.Request.Context(), userID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"rules": rules})
}

func (c *Controller) Delete(ctx *gin.Context) {
	userID := ctx.Param("user_id")
	ruleID := ctx.Param("rule_id")
	if err := c.svc.Delete(ctx.Request.Context(), userID, ruleID); err != nil {
		if service.IsNotFound(err) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "rule not found"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	if c.stream != nil {
		if err := c.stream.OnRuleDeleted(ctx.Request.Context(), ruleID); err != nil {
			c.log.Error("stream index: on delete", "err", err, "rule_id", ruleID)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}
	}
	ctx.Status(http.StatusNoContent)
}

func (c *Controller) Backtest(ctx *gin.Context) {
	userID := ctx.Param("user_id")
	ruleID := ctx.Param("rule_id")
	days, err := service.ParseDays(ctx.Query("days"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	alerts, err := c.svc.Backtest(ctx.Request.Context(), userID, ruleID, days)
	if err != nil {
		if service.IsNotFound(err) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "rule not found"})
			return
		}
		if service.IsValidation(err) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if service.IsMarketUnavailable(err) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"alerts": alerts})
}
