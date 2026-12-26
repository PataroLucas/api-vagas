package handler

import (
	"net/http"

	"github.com/PataroLucas/api-vagas/schemas"
	"github.com/gin-gonic/gin"
)

func CreateOpeningHandler(created chan<- uint) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireAdminToken(ctx) {
			return
		}
		createOpening(ctx, created)
	}
}

// @BasePath /api/v1

// @Summary Create Opening
// @Description Create a new job opening
// @Tags Openings
// @Accept json
// @Produce json
// @Security AdminBearer
// @Param request body CreateOpeningRequest true "Request body"
// @Success 200 {object} CreateOpeningResponse
// @Failure 400 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Router /opening [post]
func createOpening(ctx *gin.Context, created chan<- uint) {
	request := CreateOpeningRequest{}
	if err := ctx.ShouldBindJSON(&request); err != nil {
		sendError(ctx, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if err := request.Validate(); err != nil {
		logger.Errorf("validation error %v", err.Error())
		sendError(ctx, http.StatusBadRequest, err.Error())
		return
	}

	opening := schemas.Opening{
		Role:     request.Role,
		Company:  request.Company,
		Location: &request.Location,
		Remote:   request.Remote,
		Link:     request.Link,
		Salary:   &request.Salary,
		Source:   "manual",
		Active:   true,
	}
	opening.SetSearchText()

	if err := db.Create(&opening).Error; err != nil {
		logger.Errorf("error creating opening: %v", err)
		sendError(ctx, http.StatusInternalServerError, "error creating opening on database")
		return
	}

	// Activity logs are best effort. A full buffer must not delay the request.
	select {
	case created <- opening.ID:
	default:
	}

	sendSucess(ctx, "create-opening", opening)
}
