package handler

import (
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

func TestCreateOpeningEvents(t *testing.T) {
	t.Setenv("VAGAS_ADMIN_TOKEN", "test-admin-token")
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	if err := database.AutoMigrate(&schemas.Opening{}); err != nil {
		t.Fatal(err)
	}
	previousDB, previousLogger := db, logger
	db, logger = database, config.GetLogger("test")
	t.Cleanup(func() { db, logger = previousDB, previousLogger })

	events := make(chan uint, 1)
	router := gin.New()
	router.POST("/opening", CreateOpeningHandler(events))

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/opening", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer test-admin-token")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}

	if response := post("{}"); response.Code != http.StatusBadRequest || len(events) != 0 {
		t.Fatalf("invalid opening: status = %d, queued events = %d", response.Code, len(events))
	}

	valid := `{"role":"Engineer","company":"Company","location":"Remote","remote":true,"link":"https://example.org","salary":1000}`
	if response := post(valid); response.Code != http.StatusOK || len(events) != 1 {
		t.Fatalf("valid opening: status = %d, queued events = %d", response.Code, len(events))
	}

	// Keep the queue full to verify that logging cannot prevent another save.
	if response := post(valid); response.Code != http.StatusOK {
		t.Fatalf("opening with a full queue: status = %d", response.Code)
	}
	var count int64
	if err := database.Model(&schemas.Opening{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("saved openings = %d, error = %v", count, err)
	}

	id := <-events
	var opening schemas.Opening
	if err := database.First(&opening, id).Error; id == 0 || err != nil {
		t.Fatalf("event opening ID = %d, database lookup error = %v", id, err)
	}
}

func TestExternalOpeningCannotBeEditedOrDeleted(t *testing.T) {
	t.Setenv("VAGAS_ADMIN_TOKEN", "test-admin-token")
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

	remote := true
	salary := int64(120000)
	opening := schemas.Opening{Role: "Engineer", Company: "Greenhouse", Remote: &remote,
		Salary: &salary, Link: "https://example.org/1", Source: "greenhouse", Board: stringPointer("greenhouse"),
		ExternalID: stringPointer("1"), Active: true}
	if err := database.Create(&opening).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.PUT("/opening", UpdateOpeningHandler)
	router.DELETE("/opening", DeleteOpeningHandler)
	put := httptest.NewRequest(http.MethodPut, "/opening?id=1", strings.NewReader(`{"role":"Changed"}`))
	put.Header.Set("Authorization", "Bearer test-admin-token")
	putResponse := httptest.NewRecorder()
	router.ServeHTTP(putResponse, put)
	if putResponse.Code != http.StatusConflict {
		t.Fatalf("PUT external opening status = %d, body = %s", putResponse.Code, putResponse.Body.String())
	}
	removeRequest := httptest.NewRequest(http.MethodDelete, "/opening?id=1", nil)
	removeRequest.Header.Set("Authorization", "Bearer test-admin-token")
	removeResponse := httptest.NewRecorder()
	router.ServeHTTP(removeResponse, removeRequest)
	if removeResponse.Code != http.StatusConflict {
		t.Fatalf("DELETE external opening status = %d, body = %s", removeResponse.Code, removeResponse.Body.String())
	}
	var persisted schemas.Opening
	if err := database.First(&persisted, opening.ID).Error; err != nil || persisted.Role != "Engineer" || persisted.DeletedAt.Valid {
		t.Fatalf("external row changed: %+v error=%v", persisted, err)
	}
}

func stringPointer(value string) *string { return &value }
