package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/greyw0rks/realm/internal/guard"
)

func TestReportAssistantSendsOnlyReviewMetadata(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/chat" {
			t.Error("unexpected provider request")
		}
		var payload struct {
			Model    string
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil ||
			payload.Model != "realm-test" || len(payload.Messages) != 2 ||
			!strings.Contains(payload.Messages[1].Content, "RG005") ||
			strings.Contains(payload.Messages[1].Content, "test-output-marker") {
			t.Error("unexpected model inputs")
		}
		writeJSON(w, map[string]any{"message": map[string]string{"content": "RG005: verify the caller policy in a regression test."}})
	}))
	defer provider.Close()
	model, err := NewAssistant(provider.URL, "realm-test")
	if err != nil {
		t.Fatal(err)
	}
	result, err := model.advise(context.Background(), guard.Report{
		Target: "gno.land/r/realm/project/v1", Version: guard.Version,
		Findings: []guard.Finding{{Rule: "RG005", File: "project.gno", Line: 12, Remediation: "Verify role boundaries."}},
		Test:     &guard.TestRun{Output: "test-output-marker"},
	}, "tests")
	if err != nil || !strings.Contains(result, "RG005") {
		t.Fatalf("unexpected model result: %s %v", result, err)
	}
}
