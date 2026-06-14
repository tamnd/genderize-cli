package genderize

import (
	"testing"
)

// These tests are offline: they exercise the URI driver's pure string functions,
// which need no network. The client's HTTP behaviour is covered in genderize_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "genderize" {
		t.Errorf("Scheme = %q, want genderize", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != "api.genderize.io" {
		t.Errorf("Hosts = %v, want [api.genderize.io ...]", info.Hosts)
	}
	if info.Identity.Binary != "genderize" {
		t.Errorf("Identity.Binary = %q, want genderize", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"Michael", "name", "Michael"},
		{"alice", "name", "alice"},
		{"https://api.genderize.io?name=John", "name", "John"},
		{"genderize://name/Bob", "name", "Bob"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("name", "Michael")
	want := "https://api.genderize.io?name=Michael"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocate_unknownType(t *testing.T) {
	_, err := Domain{}.Locate("page", "something")
	if err == nil {
		t.Error("expected error for unknown type, got nil")
	}
}
