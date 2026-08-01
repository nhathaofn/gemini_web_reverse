package security

import (
	"net/url"
	"testing"
)

func TestGeneratedMediaHostPolicyRejectsLookalikesAndUnsafeURLs(t *testing.T) {
	for _, rawURL := range []string{
		"https://lh3.googleusercontent.com/media.png",
		"https://work.fife.usercontent.google.com/media.png",
	} {
		if _, err := ValidateGeneratedMediaURL(rawURL); err != nil {
			t.Fatalf("ValidateGeneratedMediaURL(%q) = %v", rawURL, err)
		}
	}
	for _, rawURL := range []string{
		"https://googleusercontent.com.evil.example/media.png",
		"http://lh3.googleusercontent.com/media.png",
		"https://user@lh3.googleusercontent.com/media.png",
		"https://lh3.googleusercontent.com:443/media.png",
	} {
		if _, err := ValidateGeneratedMediaURL(rawURL); err == nil {
			t.Fatalf("ValidateGeneratedMediaURL(%q) unexpectedly succeeded", rawURL)
		}
	}
}

func TestGeneratedMediaRedirectIsValidatedBeforeNextHop(t *testing.T) {
	previous, err := url.Parse("https://lh3.googleusercontent.com/first")
	if err != nil {
		t.Fatal(err)
	}
	trusted, err := ResolveGeneratedMediaRedirect(previous, "/second")
	if err != nil || trusted.Hostname() != "lh3.googleusercontent.com" {
		t.Fatalf("trusted redirect = %#v, %v", trusted, err)
	}
	if _, err := ResolveGeneratedMediaRedirect(previous, "https://lh3.googleusercontent.com.evil.example/next"); err == nil {
		t.Fatal("lookalike redirect unexpectedly succeeded")
	}
}
