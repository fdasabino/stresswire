package management

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/telemetry"
)

type schemaMap = map[string]any

func TestOpenAPIContract(t *testing.T) {
	file, err := os.ReadFile("../../docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract schemaMap
	if err := json.Unmarshal(file, &contract); err != nil {
		t.Fatal(err)
	}
	if contract["openapi"] != "3.1.1" || !reflect.DeepEqual(contract["security"], []any{schemaMap{"localBearer": []any{}}, schemaMap{"browserSession": []any{}}}) {
		t.Fatal("OpenAPI version or global security changed")
	}
	if err := checkReferences(contract, contract); err != nil {
		t.Fatal(err)
	}
	f := newAPIFixture(t)
	paths := contract["paths"].(schemaMap)
	seen := map[string]bool{}
	const yaml = "services: [{name: bank, route: /bank, upstream: 'http://localhost:9000'}]\n"

	for _, test := range []struct {
		method, path, template, body, media string
		revision                            uint64
		status                              int
	}{
		{method: "GET", path: "/health", status: 200},
		{method: "GET", path: "/status", status: 200},
		{method: "GET", path: "/version", status: 200},
		{method: "GET", path: "/services", status: 200},
		{"POST", "/services", "", testService, "application/json", 1, 201},
		{method: "GET", path: "/services/bank", template: "/services/{id}", status: 200},
		{"PUT", "/services/bank", "/services/{id}", strings.Replace(testService, "2s", "3s", 1), "application/json", 2, 200},
		{method: "GET", path: "/scenarios", status: 200},
		{"POST", "/scenarios", "", testScenario, "application/json", 3, 201},
		{method: "GET", path: "/scenarios/delay", template: "/scenarios/{id}", status: 200},
		{"PUT", "/scenarios/delay", "/scenarios/{id}", strings.Replace(testScenario, "5ms", "7ms", 1), "application/json", 4, 200},
		{"POST", "/scenarios/delay/activate", "/scenarios/{id}/activate", "", "", 5, 200},
		{"POST", "/scenarios/delay/deactivate", "/scenarios/{id}/deactivate", "", "", 6, 200},
		{method: "GET", path: "/config", status: 200},
		{method: "GET", path: "/config/revisions", status: 200},
		{"POST", "/config/validate", "", yaml, "application/yaml", 0, 200},
		{method: "GET", path: "/config/export", status: 200},
		{method: "GET", path: "/metrics", status: 200},
		{method: "GET", path: "/events", status: 200},
		{"DELETE", "/scenarios/delay", "/scenarios/{id}", "", "", 7, 200},
		{"DELETE", "/services/bank", "/services/{id}", "", "", 8, 200},
		{"POST", "/config/import", "", yaml, "application/yaml", 9, 200},
	} {
		path := test.template
		if path == "" {
			path = test.path
		}
		method := strings.ToLower(test.method)
		seen[method+" "+path] = true
		op := paths[path].(schemaMap)[method].(schemaMap)
		response := resolve(contract, op["responses"].(schemaMap)[strconv.Itoa(test.status)].(schemaMap))
		var tag string
		if test.revision != 0 {
			tag = etag(test.revision)
		}

		r := createRequest(test.method, test.path, test.body, test.media, tag)
		r.Header.Del("Authorization")
		unauthenticated := f.serve(r)
		checkResponse(t, contract, resolve(contract, op["responses"].(schemaMap)["401"].(schemaMap)), unauthenticated.Result().Header, unauthenticated.Body.String())
		if unauthenticated.Code != 401 {
			t.Fatalf("%s %s bypassed authentication", test.method, test.path)
		}
		if test.path == "/events" {
			f.api.recorder.Record(telemetry.Event{
				ID: f.api.recorder.Start(), Revision: f.api.control.View().Revision.ID,
				Service: "bank", Method: "GET", Path: "/bank/[redacted]", Status: 200,
				Started: time.Now().UTC(), Duration: time.Millisecond, Outcome: telemetry.Forwarded, Forwarded: true,
			})
		}
		w := f.expect(t, test.status, test.method, test.path, test.body, test.media, tag)
		checkResponse(t, contract, response, w.Result().Header, w.Body.String())

		if test.body != "" {
			raw := any(test.body)
			if test.media == "application/json" {
				if err := json.Unmarshal([]byte(test.body), &raw); err != nil {
					t.Fatal(err)
				}
			}
			input := op["requestBody"].(schemaMap)["content"].(schemaMap)[test.media].(schemaMap)["schema"].(schemaMap)
			if err := checkShape(contract, input, raw); err != nil {
				t.Fatalf("%s %s request: %v", test.method, test.path, err)
			}
		}
	}
	for path, pathItem := range paths {
		for _, method := range []string{"get", "post", "put", "delete"} {
			if strings.HasPrefix(path, "/test-") || path == "/browser/bootstrap" || path == "/browser/session" || path == "/events/stream" {
				continue // Exercised by the browser and streaming contract tests.
			}
			if _, ok := pathItem.(schemaMap)[method]; ok && !seen[method+" "+path] {
				t.Errorf("missing exercise for %s %s", method, path)
			}
		}
	}
}

func checkResponse(t *testing.T, contract, response schemaMap, headers http.Header, body string) {
	t.Helper()
	doc, ok := response["content"].(schemaMap)[headers.Get("Content-Type")].(schemaMap)
	if !ok {
		t.Fatalf("undocumented response media %s", headers.Get("Content-Type"))
	}
	var value any = body
	if headers.Get("Content-Type") == "application/json" {
		if err := json.Unmarshal([]byte(body), &value); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkShape(contract, doc["schema"].(schemaMap), value); err != nil {
		t.Fatalf("contract shape: %v, response: %s", err, body)
	}
	docHeaders, _ := response["headers"].(schemaMap)
	for name, doc := range docHeaders {
		value := headers.Get(name)
		if value == "" {
			t.Fatalf("missing response header %s", name)
		}
		if err := checkShape(contract, resolve(contract, doc.(schemaMap))["schema"].(schemaMap), value); err != nil {
			t.Fatal(err)
		}
	}
}

func reference(contract schemaMap, path string) (schemaMap, bool) {
	if !strings.HasPrefix(path, "#/") {
		return nil, false
	}
	parent := contract
	for part := range strings.SplitSeq(path[2:], "/") {
		next, ok := parent[part].(schemaMap)
		if !ok {
			return nil, false
		}
		parent = next
	}
	return parent, true
}

func resolve(contract, schema schemaMap) schemaMap {
	if path, ok := schema["$ref"].(string); ok {
		schema, _ = reference(contract, path)
	}
	return schema
}

func checkReferences(contract schemaMap, value any) error {
	switch value := value.(type) {
	case schemaMap:
		for key, item := range value {
			if key == "$ref" {
				if _, ok := reference(contract, item.(string)); !ok {
					return fmt.Errorf("unresolved reference %v", item)
				}
			} else if err := checkReferences(contract, item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range value {
			if err := checkReferences(contract, item); err != nil {
				return err
			}
		}
	}
	return nil
}

// Check the JSON Schema subset used by this contract on actual payload samples.
func checkShape(contract, schema schemaMap, value any) error {
	schema = resolve(contract, schema)
	if expected, ok := schema["const"]; ok && !reflect.DeepEqual(expected, value) {
		return fmt.Errorf("expected constant %v", expected)
	}
	if variants, ok := schema["oneOf"].([]any); ok {
		matches := 0
		for _, variant := range variants {
			if checkShape(contract, variant.(schemaMap), value) == nil {
				matches++
			}
		}
		if matches != 1 {
			return fmt.Errorf("matched %d variants", matches)
		}
	}
	if allowed, ok := schema["enum"].([]any); ok {
		match := false
		for _, item := range allowed {
			match = match || reflect.DeepEqual(item, value)
		}
		if !match {
			return fmt.Errorf("expected one of %v", allowed)
		}
	}
	switch schema["type"] {
	case "object":
		object, ok := value.(schemaMap)
		if !ok {
			return fmt.Errorf("expected object, got %T", value)
		}
		for _, required := range schema["required"].([]any) {
			if _, ok := object[required.(string)]; !ok {
				return fmt.Errorf("missing %s", required)
			}
		}
		props := schema["properties"].(schemaMap)
		for key, item := range object {
			prop, ok := props[key].(schemaMap)
			if !ok {
				return fmt.Errorf("unexpected field %s", key)
			}
			if err := checkShape(contract, prop, item); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		}
	case "array":
		items, ok := value.([]any)
		if !ok {
			return fmt.Errorf("expected array, got %T", value)
		}
		if err := checkBoundary(schema, float64(len(items)), "minItems", "maxItems"); err != nil {
			return err
		}
		for _, item := range items {
			if err := checkShape(contract, schema["items"].(schemaMap), item); err != nil {
				return err
			}
		}
	case "string":
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("expected string, got %T", value)
		}
		if pattern, ok := schema["pattern"].(string); ok {
			matches, err := regexp.MatchString(pattern, text)
			if err != nil || !matches {
				return fmt.Errorf("does not match %s (%v)", pattern, err)
			}
		}
	case "integer", "number":
		num, ok := value.(float64)
		if !ok || (schema["type"] == "integer" && math.Trunc(num) != num) {
			return fmt.Errorf("expected %v, got %v", schema["type"], value)
		}
		return checkBoundary(schema, num, "minimum", "maximum")
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("expected boolean, got %T", value)
		}
	}
	return nil
}

func checkBoundary(schema schemaMap, value float64, lower, upper string) error {
	if min, ok := schema[lower].(float64); ok && value < min {
		return fmt.Errorf("%g below %g", value, min)
	}
	if max, ok := schema[upper].(float64); ok && value > max {
		return fmt.Errorf("%g exceeds %g", value, max)
	}
	return nil
}
