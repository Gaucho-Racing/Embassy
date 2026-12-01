package service

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChunkContent(t *testing.T) {
	if got := ChunkContent(""); got != nil {
		t.Fatalf("empty content should produce no chunks, got %v", got)
	}

	short := "hello"
	if got := ChunkContent(short); len(got) != 1 || got[0] != short {
		t.Fatalf("short content should be a single chunk, got %v", got)
	}

	lines := strings.Repeat(strings.Repeat("a", 999)+"\n", 5)
	chunks := ChunkContent(strings.TrimSuffix(lines, "\n"))
	for _, c := range chunks {
		if utf8.RuneCountInString(c) > maxContentRunes {
			t.Fatalf("chunk exceeds limit: %d runes", utf8.RuneCountInString(c))
		}
		if strings.HasPrefix(c, "\n") {
			t.Fatalf("chunk should not start with the separator it was split on")
		}
	}
	if strings.Join(chunks, "\n") != strings.TrimSuffix(lines, "\n") {
		t.Fatalf("rejoined chunks should equal the original content")
	}

	multibyte := strings.Repeat("é", 4500)
	chunks = ChunkContent(multibyte)
	if len(chunks) != 3 || strings.Join(chunks, "") != multibyte {
		t.Fatalf("hard-cut multibyte content should split into 3 lossless chunks, got %d", len(chunks))
	}
}

func TestWebhookUsername(t *testing.T) {
	if got := WebhookUsername("Bharat", "Mapache"); got != "Bharat · Mapache" {
		t.Fatalf("unexpected username %q", got)
	}

	got := WebhookUsername("Discord Fan", "Clyde Corp")
	if forbiddenNamePattern.MatchString(got) {
		t.Fatalf("username still contains a forbidden word: %q", got)
	}

	long := WebhookUsername(strings.Repeat("x", 200), "Mapache")
	if utf8.RuneCountInString(long) != maxUsernameRunes || !strings.HasSuffix(long, " · Mapache") {
		t.Fatalf("long names should be truncated while keeping the label, got %q", long)
	}
}
