package gemini

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"google.golang.org/genai"
)

func TestCandidateModels(t *testing.T) {
	got := candidateModels("gemini-2.5-flash")
	if len(got) < 2 || got[0] != "gemini-2.5-flash" {
		t.Fatalf("expected primary model first, got %v", got)
	}

	// Ensure default fallback models are included without duplicates.
	seen := make(map[string]int, len(got))
	for _, m := range got {
		seen[m]++
		if seen[m] > 1 {
			t.Fatalf("duplicate model %q in %v", m, got)
		}
	}
	if got[1] != "gemini-3.5-flash" {
		t.Fatalf("expected gemini-3.5-flash as first fallback, got %v", got)
	}

	gotDefault := candidateModels("gemini-3.5-flash")
	if gotDefault[0] != "gemini-3.5-flash" || seenCount(gotDefault, "gemini-3.5-flash") != 1 {
		t.Fatalf("unexpected candidate ordering for default model: %v", gotDefault)
	}
}

func TestShouldFallbackModel(t *testing.T) {
	if shouldFallbackModel(nil) {
		t.Fatal("expected nil error not to trigger fallback")
	}
	if !shouldFallbackModel(context.DeadlineExceeded) {
		t.Fatal("expected context.DeadlineExceeded to trigger fallback")
	}

	// google.golang.org/genai returns genai.APIError by value.
	notFoundVal := fmt.Errorf("wrapped: %w", genai.APIError{Code: http.StatusNotFound, Status: "NOT_FOUND"})
	if !shouldFallbackModel(notFoundVal) {
		t.Fatal("expected 404 genai.APIError value to trigger fallback")
	}

	unavailPtr := &genai.APIError{Code: http.StatusServiceUnavailable, Status: "UNAVAILABLE"}
	if !shouldFallbackModel(unavailPtr) {
		t.Fatal("expected 503 *genai.APIError pointer to trigger fallback")
	}

	badReq := genai.APIError{Code: http.StatusBadRequest, Status: "INVALID_ARGUMENT"}
	if shouldFallbackModel(badReq) {
		t.Fatal("expected 400 INVALID_ARGUMENT not to trigger fallback")
	}
	if shouldFallbackModel(errors.New("generic network parse failure")) {
		t.Fatal("expected arbitrary error not to trigger fallback")
	}
}

func seenCount(items []string, target string) int {
	n := 0
	for _, item := range items {
		if item == target {
			n++
		}
	}
	return n
}
