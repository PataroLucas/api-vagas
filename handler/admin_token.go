package handler

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

func requireAdminToken(ctx *gin.Context) bool {
	expected := os.Getenv("VAGAS_ADMIN_TOKEN")
	parts := strings.Fields(ctx.GetHeader("Authorization"))
	if expected == "" || len(parts) != 2 || parts[0] != "Bearer" {
		sendError(ctx, http.StatusUnauthorized, "unauthorized")
		return false
	}
	expectedHash := sha256.Sum256([]byte(expected))
	providedHash := sha256.Sum256([]byte(parts[1]))
	if subtle.ConstantTimeCompare(expectedHash[:], providedHash[:]) != 1 {
		sendError(ctx, http.StatusUnauthorized, "unauthorized")
		return false
	}
	return true
}
