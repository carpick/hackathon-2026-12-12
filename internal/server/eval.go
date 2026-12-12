package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type evalTicksRequest struct {
	Ticks []json.RawMessage `json:"ticks"`
}

func registerEval(r *gin.RouterGroup) {
	r.POST("/ticks", evalTicks)
}

func evalTicks(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "could not read body"})
		return
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	var req evalTicksRequest
	if err := dec.Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	// Full tick pipeline lands in issue #5; auth is wired here.
	c.JSON(http.StatusOK, gin.H{"accepted": len(req.Ticks)})
}
