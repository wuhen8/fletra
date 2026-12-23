package secretname

import "testing"

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		" token ":      "TOKEN",
		"api-key.test": "API_KEY_TEST",
		"123":          "S_123",
		"__a---b__":    "A_B",
		"中文 name":      "NAME",
		"   ":          "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if !NamePattern.MatchString("S_123") || NamePattern.MatchString("bad-name") {
		t.Fatal("NamePattern mismatch")
	}
	if m := RefPattern.FindStringSubmatch("{{ secret.token }}"); m == nil || m[1] != "token" {
		t.Fatalf("RefPattern = %v", m)
	}
}
