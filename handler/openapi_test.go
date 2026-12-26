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
		SecurityDefinitions map[string]json.RawMessage `json:"securityDefinitions"`
		Definitions         map[string]struct {
			Properties map[string]struct {
				Type  string `json:"type"`
				Items struct {
					Ref string `json:"$ref"`
				} `json:"items"`
			} `json:"properties"`
		} `json:"definitions"`
		Paths map[string]struct {
			Get struct {
				Responses map[string]any `json:"responses"`
			} `json:"get"`
			Post struct {
				Security  []map[string][]string `json:"security"`
				Responses map[string]any        `json:"responses"`
			} `json:"post"`
			Put struct {
				Security  []map[string][]string `json:"security"`
				Responses map[string]any        `json:"responses"`
			} `json:"put"`
			Delete struct {
				Security  []map[string][]string `json:"security"`
				Responses map[string]any        `json:"responses"`
			} `json:"delete"`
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
	if _, exists := document.SecurityDefinitions["AdminBearer"]; !exists {
		t.Fatal("OpenAPI is missing the AdminBearer security definition")
	}
	for method, security := range map[string][]map[string][]string{
		"POST":   document.Paths["/opening"].Post.Security,
		"PUT":    document.Paths["/opening"].Put.Security,
		"DELETE": document.Paths["/opening"].Delete.Security,
	} {
		if len(security) != 1 {
			t.Errorf("OpenAPI %s /opening security = %#v, want AdminBearer", method, security)
			continue
		}
		if _, exists := security[0]["AdminBearer"]; !exists {
			t.Errorf("OpenAPI %s /opening does not require AdminBearer", method)
		}
	}
	for method, responses := range map[string]map[string]any{
		"POST":   document.Paths["/opening"].Post.Responses,
		"PUT":    document.Paths["/opening"].Put.Responses,
		"DELETE": document.Paths["/opening"].Delete.Responses,
	} {
		if _, exists := responses["401"]; !exists {
			t.Errorf("OpenAPI %s /opening is missing unauthorized response", method)
		}
	}
}
