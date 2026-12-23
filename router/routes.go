package router

import (
	"fmt"
	"github.com/PataroLucas/api-vagas/config"
	docs "github.com/PataroLucas/api-vagas/docs"
	"github.com/PataroLucas/api-vagas/handler"
	"github.com/gin-gonic/gin"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"net/http"
	"sync/atomic"
)

func initializeRoutes(router *gin.Engine, created chan<- uint) {
	handler.InitializeHandler()
	var requests atomic.Uint64
	router.Use(func(ctx *gin.Context) {
		requests.Add(1)
		ctx.Header("X-Content-Type-Options", "nosniff")
		ctx.Header("X-Frame-Options", "DENY")
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 1<<20)
		ctx.Next()
	})
	router.GET("/health", func(ctx *gin.Context) {
		pool, err := config.GetDatabase().DB()
		if err != nil || pool.PingContext(ctx.Request.Context()) != nil {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		ctx.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/metrics", func(ctx *gin.Context) {
		ctx.String(http.StatusOK, fmt.Sprintf("# TYPE vagas_http_requests_total counter\nvagas_http_requests_total %d\n", requests.Load()))
	})
	basePath := "/api/v1"
	docs.SwaggerInfo.BasePath = basePath
	v1 := router.Group(basePath)
	{
		v1.GET("/opening", handler.ShowOpeningHandler)

		v1.POST("/opening", handler.CreateOpeningHandler(created))

		v1.DELETE("/opening", handler.DeleteOpeningHandler)

		v1.PUT("/opening", handler.UpdateOpeningHandler)

		v1.GET("/openings", handler.ListOpeningHandler)
	}
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerfiles.Handler))
}
