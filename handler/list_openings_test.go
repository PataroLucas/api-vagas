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

func TestListOpeningMatchAllAcrossFieldsCombinesFiltersAndPaginates(t *testing.T) {
	db := listDB(t)
	fixtures := []struct {
		role, company string
		remote        bool
	}{
		{"Senior Go Engineer", "Demo Labs", true},
		{"Go Developer", "Other", true},
		{"Senior Go Engineer", "Demo Labs", true},
		{"Go Developer", "Demo Labs", false},
		{"Go Developer", "Demo Studio", true},
	}
	for id, fixture := range fixtures {
		job := schemas.Opening{Role: fixture.role, Company: fixture.company, Link: fmt.Sprintf("https://jobs.example/%d", id+1),
			Source: "manual", Active: true, Remote: &fixture.remote}
		job.SetSearchText()
		if err := db.Create(&job).Error; err != nil {
			t.Fatal(err)
		}
	}
	setListDB(t, db)

	query := url.Values{"q": {"go demo"}, "match": {"all"}, "company": {"Demo Labs"}, "modality": {"remote"}, "limit": {"1"}}
	first := requestList(query.Encode())
	var response listResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &response) != nil {
		t.Fatalf("first status=%d body=%s", first.Code, first.Body.String())
	}
	if len(response.Data) != 1 || response.Data[0].ID != 3 || response.NextCursor == nil || *response.NextCursor != "3" {
		t.Fatalf("first page=%+v", response)
	}
	query.Set("cursor", *response.NextCursor)
	second := requestList(query.Encode())
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &response) != nil {
		t.Fatalf("second status=%d body=%s", second.Code, second.Body.String())
	}
	if len(response.Data) != 1 || response.Data[0].ID != 1 || response.NextCursor != nil {
		t.Fatalf("second page=%+v", response)
	}
	if result := requestList("q=go+demo&match=all&company=Other"); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"data":[]`) {
		t.Fatalf("terms split across role/company unexpectedly matched: %d %s", result.Code, result.Body.String())
	}
	if result := requestList("q=go+demo"); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"data":[]`) {
		t.Fatalf("plain q should still match a literal substring: %d %s", result.Code, result.Body.String())
	}
}

func TestListOpeningMatchAllValidationAndLiteralWildcards(t *testing.T) {
	db := listDB(t)
	role, company, link := "C++ % Engineer", "Demo_1", "https://example.org/1"
	job := schemas.Opening{Role: role, Company: company, Link: link, Source: "manual", Active: true}
	job.SetSearchText()
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	setListDB(t, db)
	for _, query := range []string{"match=all", "q=go&match=any", "q=go&match=all&match=all", "q=a+b+c+d+e+f+g+h+i&match=all"} {
		if result := requestList(query); result.Code != http.StatusBadRequest {
			t.Errorf("query %q status=%d body=%s", query, result.Code, result.Body.String())
		}
	}
	if result := requestList("q=%25+demo_1&match=all"); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"ID":1`) {
		t.Fatalf("literal multi-term search status=%d body=%s", result.Code, result.Body.String())
	}
}

func TestListOpeningFiltersBySourceWithMatchAllAndCursor(t *testing.T) {
	db := listDB(t)
	fixtures := []struct{ source, role, company string }{
		{"manual", "Go Engineer", "Demo"},
		{"greenhouse", "Go Engineer", "Demo"},
		{"manual", "Go Developer", "Demo"},
		{"greenhouse", "Go Developer", "Demo"},
	}
	for _, fixture := range fixtures {
		job := schemas.Opening{Source: fixture.source, Role: fixture.role, Company: fixture.company, Active: true,
			Link: fmt.Sprintf("https://jobs.example/%s/%s", fixture.source, fixture.role)}
		job.SetSearchText()
		if err := db.Create(&job).Error; err != nil {
			t.Fatal(err)
		}
	}
	setListDB(t, db)

	var response listResponse
	all := requestList("q=go+demo&match=all")
	if all.Code != http.StatusOK || json.Unmarshal(all.Body.Bytes(), &response) != nil || len(response.Data) != 4 {
		t.Fatalf("unfiltered sources status=%d body=%s", all.Code, all.Body.String())
	}
	query := url.Values{"q": {"go demo"}, "match": {"all"}, "source": {"greenhouse"}, "limit": {"1"}}
	first := requestList(query.Encode())
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &response) != nil || len(response.Data) != 1 || response.Data[0].Source != "greenhouse" || response.NextCursor == nil {
		t.Fatalf("greenhouse first page status=%d body=%s", first.Code, first.Body.String())
	}
	query.Set("cursor", *response.NextCursor)
	second := requestList(query.Encode())
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &response) != nil || len(response.Data) != 1 || response.Data[0].Source != "greenhouse" || response.NextCursor != nil {
		t.Fatalf("greenhouse second page status=%d body=%s", second.Code, second.Body.String())
	}
	manual := requestList("source=manual")
	if manual.Code != http.StatusOK || json.Unmarshal(manual.Body.Bytes(), &response) != nil || len(response.Data) != 2 {
		t.Fatalf("manual source status=%d body=%s", manual.Code, manual.Body.String())
	}
	for _, invalid := range []string{"source=", "source=other", "source=manual&source=greenhouse"} {
		if result := requestList(invalid); result.Code != http.StatusBadRequest {
			t.Errorf("invalid source query %q status=%d body=%s", invalid, result.Code, result.Body.String())
		}
	}
}

func TestListOpeningRejectsUnknownRepeatedAndInvalidParameters(t *testing.T) {
	db := listDB(t)
	setListDB(t, db)
	for _, query := range []string{
		"limit=101", "limit=1&limit=2", "q=+", "unknown=x", "from=2026-12-20&to=2026-12-01",
		"modality=remoteish", "cursor=abc", "seniority=Staff", "from=2026-02-30", "match=all", "source=bad",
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
