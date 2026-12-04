// Package model contains the stable report types shared by the CLI,
// checks, renderers, and fix engine.
package model

import "time"

type Status string

const (
	Pass Status = "pass"
	Warn Status = "warn"
	Fail Status = "fail"
	Info Status = "info"
	Skip Status = "skip"
)

// Text is a bilingual, user-facing string. Technical details may remain in
// English, but every summary has a professional Persian translation.
type Text struct {
	EN string `json:"en"`
	FA string `json:"fa"`
}

func (t Text) String(lang string) string {
	if lang == "fa" && t.FA != "" {
		return t.FA
	}
	return t.EN
}

type Check struct {
	ID      string   `json:"id"`
	Title   Text     `json:"title"`
	Status  Status   `json:"status"`
	Summary Text     `json:"summary"`
	Details []string `json:"details,omitempty"`
	FixID   string   `json:"fix_id,omitempty"`
}

type Report struct {
	Tool      string         `json:"tool"`
	Version   string         `json:"version"`
	Timestamp time.Time      `json:"timestamp"`
	Language  string         `json:"language"`
	OS        string         `json:"os"`
	Arch      string         `json:"arch"`
	Checks    []Check        `json:"checks"`
	Summary   map[Status]int `json:"summary"`
}

func (r *Report) Finalize() {
	r.Summary = map[Status]int{
		Pass: 0,
		Warn: 0,
		Fail: 0,
		Info: 0,
		Skip: 0,
	}
	for _, check := range r.Checks {
		r.Summary[check.Status]++
	}
}

func (r Report) Count(status Status) int {
	if r.Summary == nil {
		return 0
	}
	return r.Summary[status]
}

func (r Report) FixIDs() []string {
	seen := map[string]bool{}
	var ids []string
	for _, check := range r.Checks {
		if check.FixID != "" && !seen[check.FixID] {
			seen[check.FixID] = true
			ids = append(ids, check.FixID)
		}
	}
	return ids
}
