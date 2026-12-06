package pharmacy

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConsumptionBoundsUseLocalCalendarDays(t *testing.T) {
	for _, c := range []struct{ zone, date, start, end string }{
		{"Asia/Kolkata", "2026-01-01", "2025-12-31T18:30:00Z", "2026-01-01T18:30:00Z"},
		{"America/New_York", "2026-03-08", "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z"},
		{"Australia/Sydney", "2026-04-05", "2026-04-04T13:00:00Z", "2026-04-05T14:00:00Z"},
	} {
		t.Run(c.zone, func(t *testing.T) {
			zone, err := time.LoadLocation(c.zone)
			require.NoError(t, err)
			date, err := time.Parse(time.DateOnly, c.date)
			require.NoError(t, err)
			observed := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
			start, end := consumptionBounds(date, date, observed, zone)
			require.Equal(t, c.start, start.UTC().Format(time.RFC3339))
			require.Equal(t, c.end, end.UTC().Format(time.RFC3339))
		})
	}
	zone, err := time.LoadLocation("Asia/Kolkata")
	require.NoError(t, err)
	date, err := time.Parse(time.DateOnly, "2026-01-02")
	require.NoError(t, err)
	observed := time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)
	start, end := consumptionBounds(date, date, observed, zone)
	require.Equal(t, "2026-01-01T18:30:00Z", start.UTC().Format(time.RFC3339))
	require.Equal(t, observed, end)
}
