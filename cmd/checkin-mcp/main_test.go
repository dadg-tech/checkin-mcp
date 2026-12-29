package main

import "testing"

func TestParseCarID(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    int64
		wantErr bool
	}{
		{name: "empty defaults to 1", raw: "", want: 1},
		{name: "whitespace defaults to 1", raw: "  ", want: 1},
		{name: "explicit 2", raw: "2", want: 2},
		{name: "trimmed", raw: " 42 ", want: 42},
		{name: "zero rejected", raw: "0", wantErr: true},
		{name: "negative rejected", raw: "-1", wantErr: true},
		{name: "non-numeric rejected", raw: "abc", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseCarID(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseCarID(%q) = %d, want error", tt.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseCarID(%q): %v", tt.raw, err)
			}
			if got != tt.want {
				t.Fatalf("parseCarID(%q) = %d, want %d", tt.raw, got, tt.want)
			}
		})
	}
}
