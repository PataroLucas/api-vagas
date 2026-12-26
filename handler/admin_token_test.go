package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PataroLucas/api-vagas/config"
	"github.com/PataroLucas/api-vagas/schemas"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestManualMutationRequiresAdminBearerToken(t *testing.T) {
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := database.AutoMigrate(&schemas.Opening{}); err != nil {
		t.Fatal(err)
	}
	previousDB, previousLogger := db, logger
	db, logger = database, config.GetLogger("test")
	t.Cleanup(func() { db, logger = previousDB, previousLogger })

	opening := schemas.Opening{Role: "Original", Company: "Demo", Link: "https://example.org", Source: "manual", Active: true}
	if err := database.Create(&opening).Error; err != nil {
		t.Fatal(err)
	}
	created := make(chan uint, 2)
	router := gin.New()
	router.POST("/opening", CreateOpeningHandler(created))
	router.PUT("/opening", UpdateOpeningHandler)
	router.DELETE("/opening", DeleteOpeningHandler)
	body := `{"role":"New","company":"Demo","location":"Remote","remote":true,"link":"https://example.org/new","salary":1000}`
	request := func(method, token string) *httptest.ResponseRecorder {
		path := "/opening"
		if method != http.MethodPost {
			path += "?id=" + fmt.Sprint(opening.ID)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	assertNoWrite := func(label, token string) {
		t.Helper()
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
			response := request(method, token)
			if response.Code != http.StatusUnauthorized {
				t.Errorf("%s %s status = %d, want 401", label, method, response.Code)
			}
			if !strings.Contains(response.Header().Get("Content-Type"), "application/json") {
				t.Errorf("%s %s content type = %q, want JSON", label, method, response.Header().Get("Content-Type"))
			}
		}
		var count int64
		if err := database.Model(&schemas.Opening{}).Count(&count).Error; err != nil || count != 1 {
			t.Errorf("%s changed row count: %d, error=%v", label, count, err)
		}
		var persisted schemas.Opening
		if err := database.First(&persisted, opening.ID).Error; err != nil || persisted.Role != "Original" || persisted.DeletedAt.Valid {
			t.Errorf("%s changed existing row: role=%q deleted=%v error=%v", label, persisted.Role, persisted.DeletedAt.Valid, err)
		}
	}

	t.Setenv("VAGAS_ADMIN_TOKEN", "")
	assertNoWrite("missing configuration", "Bearer test-token")
	t.Setenv("VAGAS_ADMIN_TOKEN", "test-token")
	assertNoWrite("missing token", "")
	assertNoWrite("invalid token", "Bearer wrong-token")

	if response := request(http.MethodPost, "Bearer test-token"); response.Code != http.StatusOK {
		t.Fatalf("authorized POST status = %d, body = %s", response.Code, response.Body.String())
	}
	if response := request(http.MethodPut, "Bearer test-token"); response.Code != http.StatusOK {
		t.Fatalf("authorized PUT status = %d, body = %s", response.Code, response.Body.String())
	}
	if response := request(http.MethodDelete, "Bearer test-token"); response.Code != http.StatusOK {
		t.Fatalf("authorized DELETE status = %d, body = %s", response.Code, response.Body.String())
	}
}
