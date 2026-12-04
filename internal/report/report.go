// Package report renders human-readable and machine-readable diagnostics.
package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/redact"
)

type Options struct {
	Language        string
	Color           bool
	ShowIdentifiers bool
}

func sanitized(input model.Report, showIdentifiers bool) model.Report {
	output := input
	output.Checks = make([]model.Check, len(input.Checks))
	for i, check := range input.Checks {
		check.Details = append([]string(nil), check.Details...)
		check.Title.EN = redact.Text(check.Title.EN, showIdentifiers)
		check.Title.FA = redact.Text(check.Title.FA, showIdentifiers)
		check.Summary.EN = redact.Text(check.Summary.EN, showIdentifiers)
		check.Summary.FA = redact.Text(check.Summary.FA, showIdentifiers)
		for j, detail := range check.Details {
			check.Details[j] = redact.Text(detail, showIdentifiers)
		}
		output.Checks[i] = check
	}
	return output
}

func JSON(input model.Report, showIdentifiers bool) ([]byte, error) {
	return json.MarshalIndent(sanitized(input, showIdentifiers), "", "  ")
}

func statusLabel(status model.Status, lang string) string {
	labels := map[model.Status]model.Text{
		model.Pass: {EN: "PASS", FA: "موفق"},
		model.Warn: {EN: "WARN", FA: "هشدار"},
		model.Fail: {EN: "FAIL", FA: "خطا"},
		model.Info: {EN: "INFO", FA: "اطلاعات"},
		model.Skip: {EN: "SKIP", FA: "ردشده"},
	}
	return labels[status].String(lang)
}

func colorCode(status model.Status) string {
	switch status {
	case model.Pass:
		return "32"
	case model.Warn:
		return "33"
	case model.Fail:
		return "31"
	case model.Info:
		return "36"
	default:
		return "90"
	}
}

func Text(input model.Report, options Options) string {
	report := sanitized(input, options.ShowIdentifiers)
	lang := options.Language
	if lang == "" {
		lang = "en"
	}
	var b strings.Builder
	title := "Salarvand NetDoctor"
	fmt.Fprintf(&b, "%s %s\n", title, report.Version)
	if lang == "fa" {
		fmt.Fprintf(&b, "سیستم‌عامل: %s | معماری: %s | زمان: %s\n\n", report.OS, report.Arch, report.Timestamp.Format(time.RFC3339))
	} else {
		fmt.Fprintf(&b, "OS: %s | Arch: %s | Time: %s\n\n", report.OS, report.Arch, report.Timestamp.Format(time.RFC3339))
	}
	for _, check := range report.Checks {
		label := statusLabel(check.Status, lang)
		if options.Color {
			label = fmt.Sprintf("\033[%sm%s\033[0m", colorCode(check.Status), label)
		}
		fmt.Fprintf(&b, "[%s] %s: %s\n", label, check.Title.String(lang), check.Summary.String(lang))
		for _, detail := range check.Details {
			if strings.TrimSpace(detail) != "" {
				fmt.Fprintf(&b, "      - %s\n", detail)
			}
		}
	}
	order := []model.Status{model.Pass, model.Warn, model.Fail, model.Info, model.Skip}
	parts := []string{}
	for _, status := range order {
		parts = append(parts, fmt.Sprintf("%s=%d", statusLabel(status, lang), report.Count(status)))
	}
	if lang == "fa" {
		fmt.Fprintf(&b, "\nخلاصه: %s\n", strings.Join(parts, "، "))
	} else {
		fmt.Fprintf(&b, "\nSummary: %s\n", strings.Join(parts, ", "))
	}
	return b.String()
}

func StatusNames() []string {
	names := []string{"pass", "warn", "fail", "info", "skip"}
	sort.Strings(names)
	return names
}
