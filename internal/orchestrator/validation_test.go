package orchestrator

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/collector"
)

func TestResolveProfileRejectsUnknown(t *testing.T) {
	_, err := ResolveProfile("bogus")
	if err == nil || !strings.Contains(err.Error(), "quick, standard, deep") {
		t.Fatalf("ResolveProfile error = %v, want valid names", err)
	}
}

func TestParseDurationRejectsNonPositive(t *testing.T) {
	for _, value := range []string{"0s", "-1s", "not-a-duration"} {
		t.Run(value, func(t *testing.T) {
			if _, err := ParseDuration(value); err == nil {
				t.Fatalf("ParseDuration(%q) succeeded, want error", value)
			}
		})
	}
	if got, err := ParseDuration("2s"); err != nil || got != 2*time.Second {
		t.Fatalf("ParseDuration(2s) = %v, %v", got, err)
	}
}

func TestEffectiveDuration(t *testing.T) {
	profile := GetProfile("quick")
	if got, err := EffectiveDuration(profile, 0); err != nil || got != 10*time.Second {
		t.Fatalf("default duration = %v, %v", got, err)
	}
	if got, err := EffectiveDuration(profile, 2*time.Second); err != nil || got != 2*time.Second {
		t.Fatalf("override duration = %v, %v", got, err)
	}
	if got := collectionTimeout(2 * time.Second); got != 32*time.Second {
		t.Fatalf("timeout = %v, want 32s", got)
	}
	if _, err := EffectiveDuration(profile, -time.Second); err == nil {
		t.Fatal("negative duration was accepted")
	}
}

func TestParseFocus(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr bool
	}{
		{name: "empty", input: ""},
		{name: "all", input: "all"},
		{name: "one", input: "network", want: []string{"network"}},
		{name: "multiple", input: "network,disk", want: []string{"network", "disk"}},
		{name: "spaces", input: " network , stacks ", want: []string{"network", "stacks"}},
		{name: "direct category", input: "stacktrace", want: []string{"stacktrace"}},
		{name: "unknown", input: "bogus", wantErr: true},
		{name: "empty item", input: "network,", wantErr: true},
		{name: "all combined", input: "all,network", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseFocus(tt.input)
			if tt.wantErr != (err != nil) {
				t.Fatalf("ParseFocus error = %v, wantErr=%v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("focus = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRunRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name string
		cfg  collector.CollectConfig
	}{
		{name: "profile", cfg: collector.CollectConfig{Profile: "bogus"}},
		{name: "focus", cfg: collector.CollectConfig{Profile: "quick", Focus: []string{"bogus"}}},
		{name: "negative duration", cfg: collector.CollectConfig{Profile: "quick", Duration: -time.Second}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := newNoHostLock(nil, tt.cfg).Run(context.Background()); err == nil {
				t.Fatal("Run succeeded, want validation error")
			}
		})
	}
}
