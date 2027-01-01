package engine

import (
	"strings"
	"testing"
)

func TestPromotionAnswerValidation(t *testing.T) {
	manifest := Manifest{Stage: "production", Asks: []string{"version"}}
	const rocket = "🚀"
	atLimit := strings.Repeat(rocket, MaxPromotionAnswerBytes/len(rocket)) + strings.Repeat("x", MaxPromotionAnswerBytes%len(rocket))
	for _, tt := range []struct {
		name, answer, errorContains string
	}{
		{"empty", "", "asks for version"},
		{"unicode spaces", "\u0085\u00a0", "asks for version"},
		{"format mark", "\ufeff", ""},
		{"ASCII at limit", strings.Repeat("x", MaxPromotionAnswerBytes), ""},
		{"UTF-8 at limit", atLimit, ""},
		{"UTF-8 over limit", atLimit + rocket, "has to be one line"},
		{"control character", "stable\u0085", "has to be one line"},
		{"line break", "a\nb", "has to be one line"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := manifest.CheckAnswers(map[string]string{"version": tt.answer})
			if tt.errorContains == "" && got != "" || !strings.Contains(got, tt.errorContains) {
				t.Errorf("got %q, want %q", got, tt.errorContains)
			}
		})
	}
}
