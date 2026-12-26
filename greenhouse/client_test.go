package greenhouse

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGreenhouseMapsPublishedJobsAndKeepsUnknownFieldsNull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/boards/demo/jobs" || r.URL.RawQuery != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"meta":{"total":2},"jobs":[{"id":10,"title":"Senior Go Engineer","company_name":"Demo","absolute_url":"https://jobs.example/10","location":{"name":"Remote, Brazil"},"first_published":"2026-12-20T10:00:00Z","updated_at":"2026-12-21T12:30:00Z"},{"id":11,"title":"Developer","company_name":"Demo","absolute_url":"https://jobs.example/11","location":{"name":"Hybrid, São Paulo"}}]}`)
	}))
	defer server.Close()

	jobs, err := testClient(server).Fetch(context.Background(), "demo", "Fallback")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 || jobs[0].Role != "Senior Go Engineer" || jobs[0].Company != "Demo" || jobs[0].ExternalID == nil || *jobs[0].ExternalID != "10" {
		t.Fatalf("mapped jobs = %#v", jobs)
	}
	if jobs[0].Source != "greenhouse" || jobs[0].Board == nil || *jobs[0].Board != "demo" || jobs[0].Remote == nil || !*jobs[0].Remote || jobs[0].Modality == nil || *jobs[0].Modality != "remote" || jobs[0].Seniority == nil || *jobs[0].Seniority != "senior" {
		t.Fatalf("first job metadata = %#v", jobs[0])
	}
	if jobs[0].PublishedAt == nil || !jobs[0].PublishedAt.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)) || jobs[0].SourceUpdatedAt == nil {
		t.Fatalf("published/updated timestamps missing: %#v", jobs[0])
	}
	if jobs[1].Location == nil || jobs[1].Remote != nil || jobs[1].Modality == nil || *jobs[1].Modality != "hybrid" || jobs[1].Salary != nil || jobs[1].PublishedAt != nil {
		t.Fatalf("unknown optional fields were invented: %#v", jobs[1])
	}
}

func TestGreenhouseUsesConfiguredCompanyWhenSourceOmitsIt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"meta":{"total":1},"jobs":[{"id":1,"title":"Engineer","absolute_url":"https://jobs.example/1"}]}`)
	}))
	defer server.Close()

	jobs, err := testClient(server).Fetch(context.Background(), "demo", "Configured Co")
	if err != nil || jobs[0].Company != "Configured Co" || jobs[0].Location != nil || jobs[0].Remote != nil {
		t.Fatalf("fallback mapping = %#v, error = %v", jobs, err)
	}
}

func TestGreenhouseDoesNotRetryRateLimitAndReturnsRetryAfter(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	_, err := testClient(server).Fetch(context.Background(), "demo", "Demo")
	fetchErr, ok := err.(*FetchError)
	if !ok || fetchErr.StatusCode != http.StatusTooManyRequests || fetchErr.RetryAfter != 2*time.Minute || requests != 1 {
		t.Fatalf("error = %#v, requests = %d", err, requests)
	}
}

func TestGreenhouseRejectsMalformedOrIncompleteSnapshots(t *testing.T) {
	responses := []string{
		`{"meta":{"total":1},"jobs":[`,
		`{"meta":{"total":2},"jobs":[{"id":1,"title":"Engineer","absolute_url":"https://jobs.example/1","company_name":"Demo"}]}`,
		`{"meta":{"total":2},"jobs":[{"id":1,"title":"Engineer","absolute_url":"https://jobs.example/1","company_name":"Demo"},{"id":1,"title":"Engineer","absolute_url":"https://jobs.example/2","company_name":"Demo"}]}`,
		`{"meta":{"total":1},"jobs":[{"id":1,"title":"Engineer","absolute_url":"http://jobs.example/1","company_name":"Demo"}]}`,
		`{"meta":{"total":1},"jobs":[{"id":1,"title":"Engineer","absolute_url":"https://user:pass@jobs.example/1","company_name":"Demo"}]}`,
	}
	for _, body := range responses {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) }))
		_, err := testClient(server).Fetch(context.Background(), "demo", "Demo")
		server.Close()
		if err == nil {
			t.Errorf("accepted invalid response: %s", body)
		}
	}
}

func TestGreenhouseValidatesBoardAndResponseSize(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		fmt.Fprint(w, strings.Repeat(" ", maxBodyBytes+1))
	}))
	defer server.Close()
	client := testClient(server)
	if _, err := client.Fetch(context.Background(), "../other", "Demo"); err == nil || called {
		t.Fatalf("invalid board reached server: err=%v called=%v", err, called)
	}
	if _, err := client.Fetch(context.Background(), "demo", "Demo"); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized body error = %v", err)
	}
}

func TestGreenhouseRejectsCrossHostRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, httptest.NewRequest(http.MethodGet, "/", nil), "https://example.net/jobs", http.StatusFound)
	}))
	defer server.Close()
	if _, err := testClient(server).Fetch(context.Background(), "demo", "Demo"); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("redirect error = %v", err)
	}
}

func testClient(server *httptest.Server) *Client {
	return newClient(server.Client(), server.URL)
}
