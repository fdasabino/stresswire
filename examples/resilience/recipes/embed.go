// Package recipes embeds the same E4 inputs distributed with the source example.
package recipes

import (
	"bytes"
	"embed"
	"fmt"
	"slices"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/resilience"
)

//go:embed stresswire.yaml recipes.yaml controls.yaml
var files embed.FS

// Demo limits the catalog to the synthetic bank, one disabled scenario and one case.
func Demo(id, listen, bank string) (config.Document, resilience.Suite, error) {
	var suite resilience.Suite
	data, err := files.ReadFile("stresswire.yaml")
	if err != nil {
		return config.Document{}, suite, err
	}
	doc, err := config.ParseDocument(bytes.NewReader(data))
	if err != nil {
		return doc, suite, err
	}
	doc.Server.Listen = &listen
	doc.Scenarios = slices.DeleteFunc(doc.Scenarios, func(s config.ScenarioDefinition) bool { return s.Name != "unavailable" })
	if len(doc.Services) != 1 || doc.Services[0].Name != "bank" || doc.Services[0].Route != "/bank" || len(doc.Scenarios) != 1 || doc.Scenarios[0].Enabled {
		return doc, suite, fmt.Errorf("unexpected embedded banking configuration")
	}
	rules := doc.Scenarios[0].Rules
	if len(rules) != 1 || rules[0].Fault.Type != "http_error" || rules[0].Fault.Status == nil || *rules[0].Fault.Status != 503 || rules[0].Fault.Probability == nil || *rules[0].Fault.Probability != 1 {
		return doc, suite, fmt.Errorf("unexpected embedded outage rule")
	}
	doc.Services[0].Upstream = "http://" + bank
	name := "recipes.yaml"
	if id == "missing-context" {
		name = "controls.yaml"
	}
	data, err = files.ReadFile(name)
	if err != nil {
		return doc, suite, err
	}
	suite, err = resilience.ParseSuite(bytes.NewReader(data))
	if err != nil {
		return doc, suite, err
	}
	suite.Tests = slices.DeleteFunc(suite.Tests, func(t resilience.Test) bool { return t.ID != id })
	if len(suite.Tests) != 1 || suite.Tests[0].Intent != resilience.IntentVerified {
		return doc, suite, fmt.Errorf("missing verified banking case %q", id)
	}
	return doc, suite, nil
}
