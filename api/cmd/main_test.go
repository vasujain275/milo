package main

import (
	"testing"
	"time"
)

func TestRecommendationTelemetryWindowSeconds(t *testing.T) {
	cases := []struct {
		window time.Duration
		want   int
	}{
		{window: 0, want: 1},
		{window: time.Nanosecond, want: 1},
		{window: time.Second, want: 1},
		{window: time.Second + time.Nanosecond, want: 2},
		{window: recommendationTelemetryInterval, want: 300},
	}
	for _, tc := range cases {
		if got := recommendationTelemetryWindowSeconds(tc.window); got != tc.want {
			t.Errorf("recommendationTelemetryWindowSeconds(%s) = %d, want %d", tc.window, got, tc.want)
		}
	}
}
