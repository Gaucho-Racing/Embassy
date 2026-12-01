package service

import (
	"regexp"
	"testing"
)

func TestGenerateInviteCode(t *testing.T) {
	pattern := regexp.MustCompile(`^EMB-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)
	seen := map[string]bool{}
	for range 1000 {
		code, err := generateInviteCode()
		if err != nil {
			t.Fatal(err)
		}
		if !pattern.MatchString(code) {
			t.Fatalf("code %q does not match the expected format", code)
		}
		if seen[code] {
			t.Fatalf("duplicate code %q in 1000 draws", code)
		}
		seen[code] = true
	}
}

func TestNormalizeInviteCode(t *testing.T) {
	if got := NormalizeInviteCode("  emb-ab12-cd34 \n"); got != "EMB-AB12-CD34" {
		t.Fatalf("unexpected normalized code %q", got)
	}
}
