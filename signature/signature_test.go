package signature

import (
	"fmt"
	"testing"
)

func TestSign(t *testing.T) {
	signature := Sign("abcdef", "x=1&y=2&z=3")

	if signature != "c9516346abf62876b6345817dba2f9a0c797ef26" {
		t.Errorf("Signature fails: %s", signature)
	}
}

func TestAppendSign(t *testing.T) {
	qs := AppendSign("abcdef", "x=1&y=2&z=3")

	if qs != "x=1&y=2&z=3&sig=c9516346abf62876b6345817dba2f9a0c797ef26" {
		t.Errorf("Append fails: %s", qs)
	}
}

func TestVerifySign(t *testing.T) {
	sign := "c9516346abf62876b6345817dba2f9a0c797ef26"

	same := VerifySign("abcdef", fmt.Sprintf("x=1&y=2&z=3&sig=%s", sign))

	if same == false {
		t.Errorf("Signature should be found in query string")
	}
}

func TestAppendSignRaw(t *testing.T) {
	qs, err := AppendSignRaw("abcdef", "w=100&h=100&op=resize")
	if err != nil {
		t.Fatal(err)
	}

	if qs != "w=100&h=100&op=resize&sig=954eec9dfa9390f8f4264e15bb95f5f54e6fe953" {
		t.Errorf("Append fails: %s", qs)
	}

	if !VerifySign("abcdef", "h=100&op=resize&w=100&sig=954eec9dfa9390f8f4264e15bb95f5f54e6fe953") {
		t.Errorf("Signature should match the sorted query string")
	}

	if _, err := AppendSignRaw("abcdef", "w=%zz"); err == nil {
		t.Errorf("An invalid query string should fail")
	}
}

func TestSHA256(t *testing.T) {
	qs := AppendSignWith(SHA256, "abcdef", "x=1&y=2&z=3")
	sig := SignWith(SHA256, "abcdef", "x=1&y=2&z=3")
	if len(sig) != 64 {
		t.Fatalf("expected a 64 characters signature, got %q", sig)
	}

	for _, tt := range []struct {
		name       string
		qs         string
		algorithms []Algorithm
		valid      bool
	}{
		{"sha256", qs, Algorithms, true},
		{"sha256 only", qs, []Algorithm{SHA256}, true},
		{"sha256 refused", qs, []Algorithm{SHA1}, false},
		{"sha1 refused", AppendSign("abcdef", "x=1&y=2&z=3"), []Algorithm{SHA256}, false},
		{"wrong key", AppendSignWith(SHA256, "other", "x=1&y=2&z=3"), Algorithms, false},
		{"wrong length", "x=1&y=2&z=3&sig=" + sig[:50], Algorithms, false},
		{"no signature", "x=1&y=2&z=3", Algorithms, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := VerifySignWith("abcdef", tt.qs, tt.algorithms); got != tt.valid {
				t.Errorf("expected %v, got %v", tt.valid, got)
			}
		})
	}

	if _, err := ParseAlgorithms([]string{"md5"}); err == nil {
		t.Error("expected an error for an unknown algorithm")
	}
}
