package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := Load(dir)
	if s.Height != DefaultHeight || s.Lang != "" || s.Mascot != "" {
		t.Fatalf("défauts : %+v", s)
	}
	s.Lang, s.Height, s.Mascot = "en", 99, NoMascot
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2 := Load(dir)
	if s2.Lang != "en" || s2.Height != MaxHeight || s2.Mascot != NoMascot {
		t.Fatalf("relu : %+v", s2)
	}
	os.WriteFile(filepath.Join(dir, FileName), []byte("{abîmé"), 0o644)
	if s3 := Load(dir); s3.Height != DefaultHeight {
		t.Fatalf("fichier abîmé : %+v", s3)
	}
}
