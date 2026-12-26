package handler

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/PataroLucas/api-vagas/schemas"
	"github.com/gin-gonic/gin"
)

// @BasePath /api/v1

// @Summary Delete Opening
// @Description Delete a job opening
// @Tags Openings
// @Accept json
// @Produce json
// @Security AdminBearer
// @Param id query string true "Opening identification"
// @Success 200 {object} DeleteOpeningResponse
// @Failure 400 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 409 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Router /opening [delete]
func DeleteOpeningHandler(ctx *gin.Context) {
	if !requireAdminToken(ctx) {
		return
	}
	id, parseErr := strconv.ParseUint(ctx.Query("id"), 10, 64)
	if parseErr != nil || id == 0 {
		sendError(ctx, http.StatusBadRequest, errParamIsRequired("id",
			"queryParameter").Error())
		return
	}
	opening := schemas.Opening{}
	if err := db.First(&opening, id).Error; err != nil {
		sendError(ctx, http.StatusNotFound, fmt.Sprintf("opening with id: %d not found", id))
		return
	}
	if opening.Source != "manual" {
		sendError(ctx, http.StatusConflict, "external opening cannot be deleted")
		return
	}

	if err := db.Delete(&opening).Error; err != nil {
		sendError(ctx, http.StatusInternalServerError, fmt.Sprintf("error deleting opening with id: %d", id))
		return
	}
	sendSucess(ctx, "delete-opening", opening)
}
