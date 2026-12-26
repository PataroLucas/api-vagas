package handler

import (
	"encoding/json"
	"os"
	"testing"
)

func TestGeneratedOpenAPIMatchesListAndErrorResponses(t *testing.T) {
	content, err := os.ReadFile("../docs/swagger.json")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Definitions map[string]struct {
			Properties map[string]struct {
				Type string `json:"type"`
				Items struct {
					Ref string `json:"$ref"`
				} `json:"items"`
			} `json:"properties"`
		} `json:"definitions"`
		Paths map[string]struct {
			Get struct {
				Responses map[string]any `json:"responses"`
			} `json:"get"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	list := document.Definitions["handler.ListOpeningsResponse"].Properties
	if list["next_cursor"].Type != "string" || list["data"].Type != "array" || list["data"].Items.Ref != "#/definitions/schemas.OpeningResponse" {
		t.Fatalf("list schema does not describe the cursor response: %#v", list)
	}
	opening := document.Definitions["schemas.OpeningResponse"].Properties
	for _, field := range []string{"ID", "Role", "Company", "Link", "Source", "ExternalID", "PublishedAt"} {
		if _, exists := opening[field]; !exists {
			t.Errorf("OpenAPI opening schema is missing %s", field)
		}
	}
	if document.Definitions["handler.ErrorResponse"].Properties["errorCode"].Type != "integer" {
		t.Fatal("OpenAPI errorCode must be an integer")
	}
	if _, exists := document.Paths["/openings"].Get.Responses["200"]; !exists {
		t.Fatal("OpenAPI is missing GET /openings success")
	}
}
