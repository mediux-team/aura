package silo

import (
	"math"
	"testing"
)

func TestSamePicture(t *testing.T) {
	const poster, almost, other, landscape = "nQcGHQQjN1hjJFj3Z3I3CAuRtjBZ", "nQcGHQQjN1hjJFj3Z3I3CAuRtjBJ", "VLcNFQZZhYtnCGeZd4lJWIeAfgjY", "aNcJJIZkBY1Eg5WJxYcFYVYQZw=="
	for _, tt := range []struct {
		a, b string
		want float64
	}{{poster, poster, 0}, {poster, almost, 0.002993}, {poster, other, 0.24243}, {landscape, "y9cJBIRWaoeKiHiQepsjYHQI1w==", 0.484118}} {
		if got := thumbhashDistance(tt.a, tt.b); math.Abs(got-tt.want) > 0.00001 {
			t.Errorf("distance = %f, want %f", got, tt.want)
		}
	}
	s := &Silo{}
	for _, tt := range []struct {
		imageType, a, b string
		want            bool
	}{
		{"poster", poster, almost, true},
		{"poster", poster, other, false},
		{"poster", poster, landscape, false},
		{"poster", poster, "", false},
		{"logo", "0a1b", "0a1b", true},
		{"logo", "0a1b", "0a1c", false},
	} {
		if got := s.SamePicture(tt.imageType, tt.a, tt.b); got != tt.want {
			t.Errorf("SamePicture(%s, %s, %s) = %v, want %v", tt.imageType, tt.a, tt.b, got, tt.want)
		}
	}
}
