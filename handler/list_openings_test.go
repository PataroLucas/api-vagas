package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/PataroLucas/api-vagas/config"
	"github.com/PataroLucas/api-vagas/schemas"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type listResponse struct {
	Message    string                    `json:"message"`
	Data       []schemas.OpeningResponse `json:"data"`
	NextCursor *string                   `json:"next_cursor"`
}

func TestListOpeningCombinesFiltersAndUsesStableCursor(t *testing.T) {
	db := listDB(t)
	for id := uint(1); id <= 12; id++ {
		role, company, location, modality, seniority := "Engineer", "Other", "Boston", "onsite", "mid"
		remote := false
		if id == 9 || id == 8 || id == 7 || id == 6 {
			role, company, location, modality, seniority, remote = "Senior Go Engineer", "Demo", "Remote, Brazil", "remote", "senior", true
		}
		published := time.Date(2026, time.December, int(id), 12, 0, 0, 0, time.UTC)
		job := schemas.Opening{Role: role, Company: company, Location: &location, Remote: &remote,
			Link: fmt.Sprintf("https://jobs.example/%d", id), Source: "greenhouse", Board: str("demo"),
			ExternalID: str(fmt.Sprint(id)), Active: true, PublishedAt: &published,
			Modality: &modality, Seniority: &seniority}
		job.SetSearchText()
		if id == 8 {
			if err := db.Create(&job).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Model(&schemas.Opening{}).Where("id = ?", job.ID).Update("active", false).Error; err != nil {
				t.Fatal(err)
			}
			continue
		}
		if id == 7 {
			job.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}
		}
		if err := db.Create(&job).Error; err != nil {
			t.Fatal(err)
		}
	}
	setListDB(t, db)

	query := url.Values{"q": {" Go "}, "company": {"Demo"}, "location": {"Brazil"},
		"modality": {"remote"}, "seniority": {"senior"}, "from": {"2026-12-01"}, "limit": {"1"}}
	first := requestList(query.Encode())
	var response listResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &response) != nil {
		t.Fatalf("response status=%d body=%s", first.Code, first.Body.String())
	}
	if len(response.Data) != 1 || response.Data[0].ID != 9 || response.NextCursor == nil || *response.NextCursor != "9" {
		t.Fatalf("first page = %+v", response)
	}
	if !strings.Contains(first.Body.String(), `"Role":"Senior Go Engineer"`) || strings.Contains(first.Body.String(), `"role":`) {
		t.Fatalf("opening JSON fields did not retain PascalCase: %s", first.Body.String())
	}
	query.Set("cursor", *response.NextCursor)
	second := requestList(query.Encode())
	if second.Code != http.StatusOK {
		t.Fatalf("second page status=%d body=%s", second.Code, second.Body.String())
	}
	if err := json.Unmarshal(second.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Data) != 1 || response.Data[0].ID != 6 || response.NextCursor != nil {
		t.Fatalf("second page = %+v", response)
	}
}

func TestListOpeningTreatsWildcardsLiterallyAndReturnsEmptyArray(t *testing.T) {
	db := listDB(t)
	role, company, link := "C++ % Engineer", "Demo_1", "https://example.org/1"
	job := schemas.Opening{Role: role, Company: company, Link: link, Source: "manual", Active: true}
	job.SetSearchText()
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	setListDB(t, db)
	if result := requestList("q=%25"); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"ID":1`) {
		t.Fatalf("literal percent query status=%d body=%s", result.Code, result.Body.String())
	}
	if result := requestList("q=_"); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"ID":1`) {
		t.Fatalf("literal underscore query status=%d body=%s", result.Code, result.Body.String())
	}
	if result := requestList("q=%25x"); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"data":[]`) {
		t.Fatalf("empty query response status=%d body=%s", result.Code, result.Body.String())
	}
}

func TestListOpeningRejectsUnknownRepeatedAndInvalidParameters(t *testing.T) {
	db := listDB(t)
	setListDB(t, db)
	for _, query := range []string{
		"limit=101", "limit=1&limit=2", "q=+", "unknown=x", "from=2026-12-20&to=2026-12-01",
		"modality=remoteish", "cursor=abc", "seniority=Staff", "from=2026-02-30",
	} {
		if result := requestList(query); result.Code != http.StatusBadRequest {
			t.Errorf("query %q status=%d body=%s", query, result.Code, result.Body.String())
		}
	}
}

func listDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:list_openings?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := db.AutoMigrate(&schemas.Opening{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func setListDB(t *testing.T, database *gorm.DB) {
	t.Helper()
	previousDB, previousLogger := db, logger
	db, logger = database, config.GetLogger("list-test")
	t.Cleanup(func() { db, logger = previousDB, previousLogger })
}

func requestList(query string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/openings?"+query, nil)
	response := httptest.NewRecorder()
	router := gin.New()
	router.GET("/api/v1/openings", ListOpeningHandler)
	router.ServeHTTP(response, request)
	return response
}

func str(value string) *string { return &value }

func TestListShowsSourceDetailsAndManualRemote(t *testing.T) {
	database := listDB(t)
	setListDB(t, database)
	remote := true
	manual := schemas.Opening{Source: "manual", Remote: &remote, Company: "Demo", Role: "Go"}
	manual.SetSearchText()
	if err := database.Create(&manual).Error; err != nil {
		t.Fatal(err)
	}
	result := requestList("modality=remote")
	if !strings.Contains(result.Body.String(), `"Modality":"remote"`) {
		t.Fatalf("no manual remote listing: %s", result.Body.String())
	}
}
