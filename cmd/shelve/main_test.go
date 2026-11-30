package main

import (
	"reflect"
	"testing"
)

func TestReorderFlags(t *testing.T) {
	known := map[string]bool{"a": true, "o": true}
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"flags first", []string{"-a", ":4000", "/src"}, []string{"-a", ":4000", "/src"}},
		{"flag after positional (the documented order)", []string{"/src", "-o", "out"}, []string{"-o", "out", "/src"}},
		{"both, mixed", []string{"-a", ":1", "/src", "-o", "out"}, []string{"-a", ":1", "-o", "out", "/src"}},
		{"equals form after positional", []string{"/src", "-o=out"}, []string{"-o=out", "/src"}},
		{"unknown flag stays put", []string{"/src", "-x", "y"}, []string{"/src", "-x", "y"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := reorderFlags(tt.in, known)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("reorderFlags(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
