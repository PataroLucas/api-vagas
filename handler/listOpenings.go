package handler

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PataroLucas/api-vagas/schemas"
	"github.com/gin-gonic/gin"
)

const defaultOpeningLimit = 20
const maxOpeningLimit = 100

var openingQueryParameters = map[string]bool{
	"q": true, "company": true, "location": true, "modality": true,
	"seniority": true, "from": true, "to": true, "limit": true, "cursor": true, "match": true, "source": true,
}

type openingQuery struct {
	q, match, source, company, location, modality, seniority string
	terms                                                    []string
	from, to                                                 *time.Time
	limit                                                    int
	cursor                                                   uint64
}

// @BasePath /api/v1
// @Summary List Openings
// @Description List active openings with combined filters and an ID cursor
// @Tags Openings
// @Produce json
// @Param q query string false "Substring of role or company"
// @Param match query string false "Optional search mode: all requires q and matches every space-separated term in role or company (maximum 8)"
// @Param source query string false "Opening source: manual or greenhouse"
// @Param company query string false "Exact company"
// @Param location query string false "Location substring"
// @Param modality query string false "remote, hybrid, onsite, or unknown"
// @Param seniority query string false "junior, mid, senior, lead, or unknown"
// @Param from query string false "Published on or after YYYY-MM-DD"
// @Param to query string false "Published on or before YYYY-MM-DD"
// @Param limit query int false "Results per page, 1-100 (default 20)"
// @Param cursor query string false "Last ID from the previous page"
// @Success 200 {object} ListOpeningsResponse
// @Failure 400 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /openings [get]
func ListOpeningHandler(ctx *gin.Context) {
	query, err := parseOpeningQuery(ctx.Request.URL.Query())
	if err != nil {
		sendError(ctx, http.StatusBadRequest, err.Error())
		return
	}
	statement := db.Model(&schemas.Opening{}).Where("active = ?", true)
	if query.match == "all" {
		for _, term := range query.terms {
			pattern := "%" + escapeLike(term) + "%"
			statement = statement.Where(`(role_normalized LIKE ? ESCAPE '\' OR company_normalized LIKE ? ESCAPE '\')`, pattern, pattern)
		}
	} else if query.q != "" {
		pattern := "%" + escapeLike(query.q) + "%"
		statement = statement.Where(`(role_normalized LIKE ? ESCAPE '\' OR company_normalized LIKE ? ESCAPE '\')`, pattern, pattern)
	}
	if query.source != "" {
		statement = statement.Where("source = ?", query.source)
	}
	if query.company != "" {
		statement = statement.Where("company_normalized = ?", query.company)
	}
	if query.location != "" {
		statement = statement.Where(`location_normalized LIKE ? ESCAPE '\'`, "%"+escapeLike(query.location)+"%")
	}
	if query.modality != "" {
		if query.modality == "unknown" {
			statement = statement.Where("modality IS NULL")
		} else {
			statement = statement.Where("modality = ?", query.modality)
		}
	}
	if query.seniority != "" {
		if query.seniority == "unknown" {
			statement = statement.Where("seniority IS NULL")
		} else {
			statement = statement.Where("seniority = ?", query.seniority)
		}
	}
	if query.from != nil {
		statement = statement.Where("published_at >= ?", *query.from)
	}
	if query.to != nil {
		statement = statement.Where("published_at < ?", query.to.AddDate(0, 0, 1))
	}
	if query.cursor != 0 {
		statement = statement.Where("id < ?", query.cursor)
	}
	openings := make([]schemas.Opening, 0, query.limit+1)
	if err := statement.Order("id DESC").Limit(query.limit + 1).Find(&openings).Error; err != nil {
		sendError(ctx, http.StatusInternalServerError, "error listing openings")
		return
	}
	var nextCursor *string
	if len(openings) > query.limit {
		openings = openings[:query.limit]
		cursor := strconv.FormatUint(uint64(openings[len(openings)-1].ID), 10)
		nextCursor = &cursor
	}
	data := make([]schemas.OpeningResponse, 0, len(openings))
	for _, opening := range openings {
		data = append(data, responseFor(opening))
	}
	ctx.JSON(http.StatusOK, ListOpeningsResponse{
		Message: "operation from handler: list-openings sucessful", Data: data, NextCursor: nextCursor,
	})
}

func parseOpeningQuery(values url.Values) (openingQuery, error) {
	query := openingQuery{limit: defaultOpeningLimit}
	for key, entries := range values {
		if !openingQueryParameters[key] {
			return openingQuery{}, invalidQuery("unknown query parameter: " + key)
		}
		if len(entries) != 1 {
			return openingQuery{}, invalidQuery("query parameter must appear once: " + key)
		}
		if strings.TrimSpace(entries[0]) == "" {
			return openingQuery{}, invalidQuery("query parameter must not be empty: " + key)
		}
	}
	readText := func(key string) (string, error) {
		if _, exists := values[key]; !exists {
			return "", nil
		}
		value := strings.TrimSpace(values.Get(key))
		if len([]rune(value)) > 120 {
			return "", invalidQuery(key + " must be 1-120 characters")
		}
		return strings.ToLower(value), nil
	}
	var err error
	if query.q, err = readText("q"); err != nil {
		return openingQuery{}, err
	}
	if query.match, err = readText("match"); err != nil {
		return openingQuery{}, err
	}
	if query.match != "" && query.match != "all" {
		return openingQuery{}, invalidQuery("invalid match mode")
	}
	if query.source, err = readText("source"); err != nil {
		return openingQuery{}, err
	}
	if query.source != "" && query.source != "manual" && query.source != "greenhouse" {
		return openingQuery{}, invalidQuery("invalid source")
	}
	if query.match == "all" {
		if query.q == "" {
			return openingQuery{}, invalidQuery("match=all requires q")
		}
		query.terms = strings.Fields(query.q)
		if len(query.terms) == 0 || len(query.terms) > 8 {
			return openingQuery{}, invalidQuery("match=all requires 1-8 terms")
		}
	}
	if query.company, err = readText("company"); err != nil {
		return openingQuery{}, err
	}
	if query.location, err = readText("location"); err != nil {
		return openingQuery{}, err
	}
	if query.modality, err = readText("modality"); err != nil {
		return openingQuery{}, err
	}
	if query.seniority, err = readText("seniority"); err != nil {
		return openingQuery{}, err
	}
	if query.modality != "" && !oneOf(query.modality, "remote", "hybrid", "onsite", "unknown") {
		return openingQuery{}, invalidQuery("invalid modality")
	}
	if query.seniority != "" && !oneOf(query.seniority, "junior", "mid", "senior", "lead", "unknown") {
		return openingQuery{}, invalidQuery("invalid seniority")
	}
	if raw := values.Get("from"); raw != "" {
		query.from, err = parseQueryDate(raw)
		if err != nil {
			return openingQuery{}, invalidQuery("invalid from date")
		}
	}
	if raw := values.Get("to"); raw != "" {
		query.to, err = parseQueryDate(raw)
		if err != nil {
			return openingQuery{}, invalidQuery("invalid to date")
		}
	}
	if query.from != nil && query.to != nil && query.from.After(*query.to) {
		return openingQuery{}, invalidQuery("from must not be after to")
	}
	if raw := values.Get("limit"); raw != "" {
		query.limit, err = strconv.Atoi(raw)
		if err != nil || query.limit < 1 || query.limit > maxOpeningLimit {
			return openingQuery{}, invalidQuery("invalid limit")
		}
	}
	if raw := values.Get("cursor"); raw != "" {
		query.cursor, err = strconv.ParseUint(raw, 10, 64)
		if err != nil || query.cursor == 0 {
			return openingQuery{}, invalidQuery("invalid cursor")
		}
	}
	return query, nil
}

func parseQueryDate(value string) (*time.Time, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil || parsed.Format("2006-01-02") != value {
		return nil, errors.New("invalid date")
	}
	return &parsed, nil
}

func invalidQuery(message string) error { return queryError(message) }

type queryError string

func (e queryError) Error() string { return string(e) }

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func oneOf(value string, options ...string) bool {
	for _, option := range options {
		if value == option {
			return true
		}
	}
	return false
}

func responseFor(opening schemas.Opening) schemas.OpeningResponse {
	var deletedAt *time.Time
	if opening.DeletedAt.Valid {
		deletedAt = &opening.DeletedAt.Time
	}
	return schemas.OpeningResponse{
		ID: opening.ID, CreatedAt: opening.CreatedAt, UpdatedAt: opening.UpdatedAt,
		DeletedAt: deletedAt, Role: opening.Role, Company: opening.Company,
		Location: opening.Location, Remote: opening.Remote, Link: opening.Link,
		Salary: opening.Salary, Source: opening.Source, Board: opening.Board,
		ExternalID: opening.ExternalID, Active: opening.Active, PublishedAt: opening.PublishedAt,
		Modality: opening.Modality, Seniority: opening.Seniority,
		FirstSeenAt: opening.FirstSeenAt, LastSeenAt: opening.LastSeenAt,
		SourceUpdatedAt: opening.SourceUpdatedAt, ClosedAt: opening.ClosedAt,
	}
}
