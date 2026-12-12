package controller

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// maxRuleBody caps POST /rules payloads.
const maxRuleBody = 1 << 20

// readBody reads at most limit bytes; it writes 413/400 and returns ok=false on failure.
func readBody(ctx *gin.Context, limit int64) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, limit))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return nil, false
		}
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "could not read body"})
		return nil, false
	}
	return body, true
}
