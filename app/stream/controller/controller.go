package controller

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/carpick/hackathon-2026-12-12/app/stream"
	"github.com/carpick/hackathon-2026-12-12/internal/timefmt"
	"github.com/gin-gonic/gin"
)

// maxTicksBody caps a POST /eval/ticks batch.
const maxTicksBody = 16 << 20

type Controller struct {
	svc *stream.Service
}

func New(svc *stream.Service) *Controller {
	return &Controller{svc: svc}
}

type ticksRequest struct {
	Ticks []tickJSON `json:"ticks"`
}

type tickJSON struct {
	Symbol    string   `json:"symbol"`
	Price     *float64 `json:"price"`
	Timestamp string   `json:"timestamp"`
}

func (c *Controller) PostTicks(ctx *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxTicksBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "could not read body"})
		return
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	var req ticksRequest
	if err := dec.Decode(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}

	ticks := make([]stream.Tick, 0, len(req.Ticks))
	for i, t := range req.Ticks {
		if t.Symbol == "" {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": fmtIndex(i, "symbol must not be empty")})
			return
		}
		if t.Price == nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": fmtIndex(i, "price is required")})
			return
		}
		if !isFinite(*t.Price) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": fmtIndex(i, "price must be finite")})
			return
		}
		ts, err := timefmt.ParseRFC3339(t.Timestamp)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": fmtIndex(i, "invalid timestamp")})
			return
		}
		ticks = append(ticks, stream.Tick{Symbol: t.Symbol, Price: *t.Price, Timestamp: ts})
	}

	n, err := c.svc.ProcessEvalBatch(ctx.Request.Context(), ticks)
	if err != nil {
		if stream.IsValidation(err) {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"accepted": n})
}

func fmtIndex(i int, msg string) string {
	return "ticks[" + itoa(i) + "]: " + msg
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func isFinite(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}
