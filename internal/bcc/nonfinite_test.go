package bcc

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestNonFiniteTabularFieldsRemainStrings(t *testing.T) {
	for _, value := range []string{"nan", "inf", "Infinity"} {
		for _, tt := range []struct {
			name   string
			header string
			key    string
			line   string
		}{
			{name: "path", header: "TIME COMM PID FD ERR PATH", key: "path", line: "12:00 curl 123 4 0 %s"},
			{name: "file", header: "TIME COMM PID FILE", key: "file", line: "12:00 curl 123 %s"},
			{name: "host", header: "TIME PID COMM HOST LAT(ms)", key: "host", line: "12:00 123 curl %s 5"},
		} {
			t.Run(tt.name+"/"+value, func(t *testing.T) {
				raw := tt.header + "\n" + fmt.Sprintf(tt.line, value) + "\n"
				events, _, err := ParseTabularEventsForTool(tt.name, raw, 10)
				if err != nil {
					t.Fatalf("parse %s: %v", tt.name, err)
				}
				if len(events) != 1 {
					t.Fatalf("events = %v", events)
				}
				if got := events[0].Details[tt.key]; got != value {
					t.Fatalf("%s = %#v, want string %q", tt.key, got, value)
				}
				if _, err := json.Marshal(events); err != nil {
					t.Fatalf("marshal events with %s: %v", value, err)
				}
			})
		}
	}
}
