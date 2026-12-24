package config

import (
	"path/filepath"
	"testing"
)

func TestSettingsMirrorPersistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "instances")
	s := NewStore(dir)

	st, err := s.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings missing: %v", err)
	}
	if st.Mirror != "" {
		t.Fatalf("expected empty mirror, got %q", st.Mirror)
	}

	if err := s.SaveSettings(&Settings{Mirror: "https://proxy.example.com/"}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	st, err = s.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings saved: %v", err)
	}
	if st.Mirror != "https://proxy.example.com" {
		t.Fatalf("expected normalized mirror, got %q", st.Mirror)
	}

	if err := s.SaveSettings(&Settings{Mirror: "not-a-url"}); err == nil {
		t.Fatal("expected invalid mirror URL to fail")
	}

	if err := s.SaveSettings(&Settings{Mirror: ""}); err != nil {
		t.Fatalf("clear mirror: %v", err)
	}
	st, err = s.LoadSettings()
	if err != nil || st.Mirror != "" {
		t.Fatalf("expected cleared mirror, got %q (err=%v)", st.Mirror, err)
	}
}
