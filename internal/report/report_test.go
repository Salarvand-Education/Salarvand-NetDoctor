package report

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
)

func sampleReport() model.Report {
	report := model.Report{
		Tool:      "salarvand-netdoctor",
		Version:   "test",
		Timestamp: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Language:  "en",
		OS:        "linux",
		Arch:      "amd64",
		Checks: []model.Check{
			{
				ID:      "test",
				Title:   model.Text{EN: "Test", FA: "آزمایش"},
				Status:  model.Warn,
				Summary: model.Text{EN: "Address 8.8.8.8", FA: "آدرس 8.8.8.8"},
				Details: []string{"gateway 192.0.2.1"},
			},
		},
	}
	report.Finalize()
	return report
}

func TestJSONRedactsIdentifiers(t *testing.T) {
	content, err := JSON(sampleReport(), false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "8.8.8.8") || strings.Contains(string(content), "192.0.2.1") {
		t.Fatalf("report contains raw identifiers: %s", content)
	}
	var decoded map[string]any
	if err := json.Unmarshal(content, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
}

func TestJSONCanShowIdentifiers(t *testing.T) {
	content, err := JSON(sampleReport(), true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "8.8.8.8") {
		t.Fatal("explicitly requested identifiers are missing")
	}
}

func TestTextLanguages(t *testing.T) {
	persian := Text(sampleReport(), Options{Language: "fa"})
	if !strings.Contains(persian, "آزمایش") || !strings.Contains(persian, "هشدار") {
		t.Fatalf("Persian output missing: %s", persian)
	}
	english := Text(sampleReport(), Options{Language: "en"})
	if !strings.Contains(english, "Test") || !strings.Contains(english, "WARN") {
		t.Fatalf("English output missing: %s", english)
	}
}
