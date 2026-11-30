package search

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestFuseRRFBoostsOverlap(t *testing.T) {
	idA := uuid.New()
	idB := uuid.New()
	idC := uuid.New()

	fused := FuseRRF(
		[]uuid.UUID{idA, idB},
		map[uuid.UUID]float64{idA: 0.91, idB: 0.85},
		[]uuid.UUID{idB, idC},
		60,
		1.0,
		1.0,
	)

	if len(fused) != 3 {
		t.Fatalf("expected 3 fused results, got %d", len(fused))
	}
	// idB appears in both rank lists so it should outrank single-list matches.
	if fused[0].PhotoID != idB {
		t.Fatalf("expected overlapping photo %s to rank first, got %s", idB, fused[0].PhotoID)
	}
}

func TestInferQueryHints(t *testing.T) {
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	hints := InferQueryHints("Show screenshots of invoices taken in December", now)

	if hints.IsScreenshot == nil || !*hints.IsScreenshot {
		t.Fatal("expected IsScreenshot hint to be true")
	}
	if hints.IsDocument == nil || !*hints.IsDocument {
		t.Fatal("expected IsDocument hint to be true")
	}
	if hints.DateFrom == nil || hints.DateFrom.Year() != 2025 || hints.DateFrom.Month() != time.December {
		t.Fatalf("expected December 2025 range, got %v", hints.DateFrom)
	}
}
