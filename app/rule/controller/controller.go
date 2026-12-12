package controller

import (
	"io"
	"net/http"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/rule/repository"
	"github.com/carpick/hackathon-2026-12-12/app/rule/service"
	"github.com/carpick/hackathon-2026-12-12/app/stream"
	"github.com/gin-gonic/gin"
)

type Controller struct {
	svc    *service.Service
	stream *stream.Service
	repo   *repository.Repository
}

func New(svc *service.Service, repo *repository.Repository, streamSvc *stream.Service) *Controller {
	return &Controller{svc: svc, repo: repo, stream: streamSvc}
}

func (c *Controller) Create(ctx *gin.Context) {
	userID := ctx.Param("user_id")
	body, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "could not read body"})
		return
	}
	ruleID, err := c.svc.Create(ctx.Request.Context(), userID, body)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if c.stream != nil && c.repo != nil {
		if rule, err := c.repo.GetByID(ctx.Request.Context(), ruleID); err == nil {
			_ = c.stream.OnRuleCreated(ctx.Request.Context(), rule)
		}
	}
	ctx.JSON(http.StatusCreated, gin.H{"rule_id": ruleID})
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
		_ = c.stream.OnRuleDeleted(ctx.Request.Context(), ruleID)
	}
	ctx.Status(http.StatusNoContent)
}

func (c *Controller) Backtest(ctx *gin.Context) {
	userID := ctx.Param("user_id")
	ruleID := ctx.Param("rule_id")
	rule, err := c.svc.GetForBacktest(ctx.Request.Context(), userID, ruleID)
	if err != nil {
		if service.IsNotFound(err) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "rule not found"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	cond, err := engine.ParseStoredCondition(rule.Condition)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "stored rule invalid"})
		return
	}
	if ok, reason := engine.BacktestAllowed(cond, rule.Mode); !ok {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": reason})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"alerts": []any{}})
}
