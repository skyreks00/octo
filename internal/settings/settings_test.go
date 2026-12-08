package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := Load(dir)
	if s.Height != DefaultHeight || s.Lang != "" || s.Light {
		t.Fatalf("défauts : %+v", s)
	}
	s.Lang, s.Light, s.Height, s.HideMascot = "en", true, 99, true
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2 := Load(dir)
	if s2.Lang != "en" || !s2.Light || s2.Height != MaxHeight || !s2.HideMascot {
		t.Fatalf("relu : %+v", s2)
	}
	os.WriteFile(filepath.Join(dir, FileName), []byte("{abîmé"), 0o644)
	if s3 := Load(dir); s3.Height != DefaultHeight {
		t.Fatalf("fichier abîmé : %+v", s3)
	}
}
