package firestore

import (
	"testing"

	cloudfr "cloud.google.com/go/firestore"
)

func TestNewStorageValidation(t *testing.T) {
	if _, err := NewStorage(nil, "vanity_urls"); err == nil {
		t.Error("expected error when client is nil")
	}
	if _, err := NewStorage(&cloudfr.Client{}, ""); err == nil {
		t.Error("expected error when collection is empty")
	}
	if _, err := NewStorage(&cloudfr.Client{}, "   "); err == nil {
		t.Error("expected error when collection is whitespace")
	}
}

func TestEncodeDecodePathRoundTrip(t *testing.T) {
	tests := []struct {
		raw     string
		encoded string
		decoded string
	}{
		{"/my-repo", "my-repo", "/my-repo"},
		{"my-repo", "my-repo", "/my-repo"},
		{"/a/b/c", "a%2Fb%2Fc", "/a/b/c"},
		{"/pkg/v2.0+beta", "pkg%2Fv2.0+beta", "/pkg/v2.0+beta"},
	}

	for _, tc := range tests {
		enc := encodePath(tc.raw)
		if enc != tc.encoded {
			t.Errorf("encodePath(%q) = %q, want %q", tc.raw, enc, tc.encoded)
		}
		dec, err := decodePath(enc)
		if err != nil {
			t.Fatalf("decodePath(%q) error = %v", enc, err)
		}
		if dec != tc.decoded {
			t.Errorf("decodePath(%q) = %q, want %q", enc, dec, tc.decoded)
		}
	}

	if _, err := decodePath("%ZZ"); err == nil {
		t.Error("expected error for invalid escape sequence, got nil")
	}
}
