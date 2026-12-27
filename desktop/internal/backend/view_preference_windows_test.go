package backend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestViewPreferenceDefaultsToListAndPersistsCards(t *testing.T) {
	root := filepath.Join(rootForTest(t), "resources")
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("TPMSMART_LANG", "zh-Hans")
	r, err := appearance(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Prefs["view"] != "list" {
		t.Fatalf("默认视图应为 list: %q", r.Prefs["view"])
	}
	r, err = appearance(root, Values{"view": "cards"})
	if err != nil || r.Prefs["view"] != "cards" {
		t.Fatal(err, r.Prefs["view"])
	}
	if _, err = appearance(root, Values{"view": "tiles"}); err == nil {
		t.Fatal("非法视图值应被拒绝")
	}
	var saved map[string]string
	if err = readJSON(filepath.Join(dir, "TPMSmartCard", "settings.json"), &saved); err != nil || saved["view"] != "cards" {
		t.Fatal(err, saved, os.ErrInvalid)
	}
}
