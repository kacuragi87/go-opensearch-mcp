package config

import (
	"testing"
	"time"
)

func TestDurationDecoding(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    time.Duration
		wantErr bool
	}{
		{"seconds", "30s", 30 * time.Second, false},
		{"minutes", "5m", 5 * time.Minute, false},
		{"zero", "0s", 0, false},
		{"bare number is invalid", "30", 0, true},
		{"garbage", "soon", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d Duration
			err := d.UnmarshalText([]byte(tt.input))
			if tt.wantErr {
				if err == nil {
					t.Fatalf("UnmarshalText(%q) = nil error; want error", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unmarshal error: %v", err)
			}
			if time.Duration(d) != tt.want {
				t.Errorf("got %v; want %v", time.Duration(d), tt.want)
			}
		})
	}
}
