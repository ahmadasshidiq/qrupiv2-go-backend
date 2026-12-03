package billing

import (
	"testing"
	"time"

	"clasenna-go-backend/libs/models"
)

func TestAddOnAmountProratesRemainingPeriod(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 180)
	sub := &models.Subscription{PricePerStudent: 60000, StartAt: &start, EndAt: &end}

	if got := AddOnAmount(sub, 5, start); got != 300000 {
		t.Fatalf("full period: got %d, want 300000", got)
	}
	if got := AddOnAmount(sub, 5, start.AddDate(0, 0, 90)); got != 150000 {
		t.Fatalf("half period: got %d, want 150000", got)
	}
	if got := AddOnAmount(sub, 5, end.Add(time.Hour)); got != 0 {
		t.Fatalf("after end: got %d, want 0", got)
	}
}

func TestIsReadAction(t *testing.T) {
	for action, want := range map[string]bool{"get-all": true, "get-by-id": true, "get-overview": true, "export": true, "create": false, "import": false, "archive": false} {
		if IsReadAction(action) != want {
			t.Errorf("IsReadAction(%q) != %v", action, want)
		}
	}
}
