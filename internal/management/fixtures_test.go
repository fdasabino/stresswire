package management

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stresswire/stresswire/internal/config"
)

func TestDesignHandoffFixturesConform(t *testing.T) {
	contract := readContract(t)
	operations := map[string]schemaMap{}
	for _, rawPath := range contract["paths"].(schemaMap) {
		for _, rawAction := range rawPath.(schemaMap) {
			action, ok := rawAction.(schemaMap)
			if ok {
				operations[action["operationId"].(string)] = action
			}
		}
	}
	fixtureFile, err := os.ReadFile("../../docs/design-handoff/synthetic-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Responses []struct {
			Operation string
			Status    int
			Headers   map[string]string
			Body      any
		}
		Stream []struct {
			Event string
			ID    string
			Data  any
		}
	}
	if err := json.Unmarshal(fixtureFile, &fixtures); err != nil {
		t.Fatal(err)
	}
	for i, entry := range fixtures.Responses {
		t.Run(fmt.Sprintf("%s-%d-%d", entry.Operation, entry.Status, i), func(t *testing.T) {
			operation := operations[entry.Operation]
			if operation == nil {
				t.Fatal("missing operation")
			}
			res, ok := operation["responses"].(schemaMap)[strconv.Itoa(entry.Status)].(schemaMap)
			if !ok {
				t.Fatal("missing response status")
			}
			response := resolve(contract, res)
			content := response["content"].(schemaMap)
			if item, ok := content["application/json"].(schemaMap); ok {
				if err := checkShape(contract, item["schema"].(schemaMap), entry.Body); err != nil {
					t.Fatal(err)
				}
			} else {
				item := content["application/yaml"].(schemaMap)
				if err := checkShape(contract, item["schema"].(schemaMap), entry.Body); err != nil {
					t.Fatal(err)
				}
				if _, err := config.Parse(strings.NewReader(entry.Body.(string))); err != nil {
					t.Fatal(err)
				}
			}
			if expected, ok := response["headers"].(schemaMap); ok {
				for name, header := range expected {
					if val := entry.Headers[name]; val != "" {
						if err := checkShape(contract, resolve(contract, header.(schemaMap))["schema"].(schemaMap), val); err != nil {
							t.Fatal(err)
						}
					} else if entry.Status < 300 {
						t.Fatalf("fixture missing %s", name)
					}
				}
			}
			if strings.Contains(fmt.Sprint(entry.Body), "Bearer ") || strings.Contains(fmt.Sprint(entry.Body), "StresswireSession ") {
				t.Fatal("fixture includes credential data")
			}
		})
	}
	stream := operations["streamEvents"]["responses"].(schemaMap)["200"].(schemaMap)["x-event-data"].(schemaMap)
	for _, frame := range fixtures.Stream {
		t.Run(frame.Event, func(t *testing.T) {
			if _, ok := parseCursor(frame.ID); !ok {
				t.Fatal("invalid fixture cursor")
			}
			if err := checkShape(contract, stream[frame.Event].(schemaMap), frame.Data); err != nil {
				t.Fatal(err)
			}
		})
	}
}
