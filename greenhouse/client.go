package greenhouse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PataroLucas/api-vagas/schemas"
)

const maxBodyBytes = 10 << 20

var boardPattern = regexp.MustCompile(`^[a-z0-9_-]{1,80}$`)

type Client struct {
	httpClient *http.Client
	baseURL    string
}

type FetchError struct {
	StatusCode int
	RetryAfter time.Duration
}

func (e *FetchError) Error() string {
	if e.StatusCode == http.StatusTooManyRequests {
		return fmt.Sprintf("Greenhouse returned HTTP 429; retry after %s", e.RetryAfter)
	}
	return fmt.Sprintf("Greenhouse returned HTTP %d", e.StatusCode)
}

type boardResponse struct {
	Meta struct {
		Total *int `json:"total"`
	} `json:"meta"`
	Jobs json.RawMessage `json:"jobs"`
}

type greenhouseJob struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	CompanyName string `json:"company_name"`
	AbsoluteURL string `json:"absolute_url"`
	Location    *struct {
		Name string `json:"name"`
	} `json:"location"`
	FirstPublished string `json:"first_published"`
	UpdatedAt      string `json:"updated_at"`
}

func NewClient() *Client {
	return newClient(&http.Client{}, "https://boards-api.greenhouse.io")
}

func newClient(client *http.Client, baseURL string) *Client {
	copy := *client
	copy.Timeout = 15 * time.Second
	copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{httpClient: &copy, baseURL: strings.TrimRight(baseURL, "/")}
}

func (c *Client) Fetch(ctx context.Context, board, company string) ([]schemas.Opening, error) {
	if !boardPattern.MatchString(board) {
		return nil, errors.New("invalid Greenhouse board token")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.baseURL+"/v1/boards/"+url.PathEscape(board)+"/jobs", nil)
	if err != nil {
		return nil, fmt.Errorf("create Greenhouse request: %w", err)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request Greenhouse board: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &FetchError{StatusCode: response.StatusCode, RetryAfter: retryAfter(response.Header.Get("Retry-After"), time.Now())}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read Greenhouse response: %w", err)
	}
	if len(body) > maxBodyBytes {
		return nil, fmt.Errorf("Greenhouse response exceeds %d bytes", maxBodyBytes)
	}
	var payload boardResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode complete Greenhouse response: %w", err)
	}
	if payload.Meta.Total == nil || len(payload.Jobs) == 0 || payload.Jobs[0] != '[' {
		return nil, errors.New("Greenhouse response must contain meta.total and a jobs array")
	}
	var jobs []greenhouseJob
	if err := json.Unmarshal(payload.Jobs, &jobs); err != nil {
		return nil, fmt.Errorf("decode Greenhouse jobs: %w", err)
	}
	if *payload.Meta.Total != len(jobs) {
		return nil, fmt.Errorf("Greenhouse total %d does not match returned jobs %d", *payload.Meta.Total, len(jobs))
	}
	if len(jobs) == 0 {
		return nil, errors.New("Greenhouse returned an empty snapshot; refusing to close existing openings")
	}

	openings := make([]schemas.Opening, 0, len(jobs))
	seen := make(map[int64]struct{}, len(jobs))
	for _, job := range jobs {
		if job.ID <= 0 {
			return nil, errors.New("Greenhouse job id must be positive")
		}
		if _, exists := seen[job.ID]; exists {
			return nil, fmt.Errorf("Greenhouse response contains duplicate job id %d", job.ID)
		}
		seen[job.ID] = struct{}{}
		job.Title = strings.TrimSpace(job.Title)
		if job.Title == "" {
			return nil, fmt.Errorf("Greenhouse job %d has no title", job.ID)
		}
		job.CompanyName = strings.TrimSpace(job.CompanyName)
		if job.CompanyName == "" {
			job.CompanyName = strings.TrimSpace(company)
		}
		if job.CompanyName == "" {
			return nil, fmt.Errorf("Greenhouse job %d has no company", job.ID)
		}
		link, err := url.Parse(job.AbsoluteURL)
		if err != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil {
			return nil, fmt.Errorf("Greenhouse job %d has an invalid HTTPS link", job.ID)
		}
		var location *string
		if job.Location != nil && strings.TrimSpace(job.Location.Name) != "" {
			name := strings.TrimSpace(job.Location.Name)
			location = &name
		}
		publishedAt, err := parseOptionalTime(job.FirstPublished)
		if err != nil {
			return nil, fmt.Errorf("Greenhouse job %d has invalid first_published: %w", job.ID, err)
		}
		updatedAt, err := parseOptionalTime(job.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("Greenhouse job %d has invalid updated_at: %w", job.ID, err)
		}
		boardName, externalID := board, strconv.FormatInt(job.ID, 10)
		modality, remote := classifyModality(value(location))
		openings = append(openings, schemas.Opening{
			Role: job.Title, Company: job.CompanyName, Location: location, Remote: remote,
			Link: job.AbsoluteURL, Source: "greenhouse", Board: &boardName,
			ExternalID: &externalID, Active: true, PublishedAt: publishedAt,
			SourceUpdatedAt: updatedAt, Modality: modality, Seniority: classifySeniority(job.Title),
		})
	}
	return openings, nil
}

func retryAfter(value string, now time.Time) time.Duration {
	if seconds, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil && date.After(now) {
		return date.Sub(now)
	}
	return 0
}

func parseOptionalTime(value string) (*time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func classifyModality(location string) (*string, *bool) {
	text := strings.ToLower(location)
	remote := containsTerm(text, "remote", "remoto", "remota")
	hybrid := containsTerm(text, "hybrid", "híbrido", "híbrida")
	onsite := containsTerm(text, "onsite", "on-site", "presencial")
	if boolCount(remote, hybrid, onsite) != 1 {
		return nil, nil
	}
	if remote {
		return stringPointer("remote"), boolPointer(true)
	}
	if onsite {
		return stringPointer("onsite"), boolPointer(false)
	}
	return stringPointer("hybrid"), nil
}

func classifySeniority(title string) *string {
	text := strings.ToLower(title)
	var match string
	for _, term := range []string{"junior", "mid", "senior", "lead"} {
		if containsTerm(text, term) {
			if match != "" {
				return nil
			}
			match = term
		}
	}
	if match == "" {
		return nil
	}
	return &match
}

func containsTerm(text string, terms ...string) bool {
	for _, term := range terms {
		if regexp.MustCompile(`(^|[^\pL\pN])` + regexp.QuoteMeta(term) + `([^\pL\pN]|$)`).MatchString(text) {
			return true
		}
	}
	return false
}

func boolCount(values ...bool) int {
	count := 0
	for _, value := range values {
		if value {
			count++
		}
	}
	return count
}

func stringPointer(value string) *string { return &value }
func boolPointer(value bool) *bool       { return &value }
func value(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
