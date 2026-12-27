package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var languageOrder = []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "fr", "de", "es", "it", "pt", "ru"}
var choices = map[string][]string{
	"appearance": {"system", "light", "dark"}, "font": {"system", "sarasa", "maple"},
	"sidebar": {"folded", "expanded"}, "transparent": {"off", "on"},
	"preset": {"minimal", "executive", "tech", "gold", "cute", "glass"},
	"view":   {"list", "cards"},
}

func displayLanguage() string {
	if v := os.Getenv("TPMSMART_LANG"); v != "" {
		return v
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	id, _, _ := kernel.NewProc("GetUserDefaultUILanguage").Call()
	var buf [85]uint16
	kernel.NewProc("LCIDToLocaleName").Call(id, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	return windows.UTF16ToString(buf[:])
}
func resolveLanguage(raw string, codes []string) string {
	key := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), "_", "-"))
	for _, code := range codes {
		if strings.EqualFold(key, code) {
			return code
		}
	}
	base, _, _ := strings.Cut(key, "-")
	switch base {
	case "zh", "tw", "cht", "cn", "chs", "chinese":
		for _, part := range strings.Split(key, "-") {
			if slices.Contains([]string{"hant", "tw", "hk", "mo", "cht"}, part) {
				return "zh-Hant"
			}
		}
		return "zh-Hans"
	case "jp":
		base = "ja"
	case "kr":
		base = "ko"
	}
	if slices.Contains(codes, base) {
		return base
	}
	return "zh-Hans"
}
func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}
func readLocale(path string) (Values, error) {
	var raw map[string]json.RawMessage
	if err := readJSON(path, &raw); err != nil {
		return nil, err
	}
	table := Values{}
	for k, v := range raw {
		var text string
		if json.Unmarshal(v, &text) != nil {
			var parts []string
			if json.Unmarshal(v, &parts) != nil {
				continue
			}
			text = strings.Join(parts, "")
		}
		if text != "" {
			table[k] = text
		}
	}
	return table, nil
}
func loadLabels(root, requested string) (Result, error) {
	var result Result
	dir := filepath.Join(root, "Config", "locales")
	files, err := os.ReadDir(dir)
	if err != nil {
		return result, err
	}
	tables := map[string]Values{}
	codes := slices.Clone(languageOrder)
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		code := strings.TrimSuffix(file.Name(), ".json")
		table, err := readLocale(filepath.Join(dir, file.Name()))
		if err != nil {
			return result, err
		}
		tables[code] = table
		if !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	if tables["zh-Hans"] == nil || tables["en"] == nil {
		return result, errors.New("Config/locales: zh-Hans / en")
	}
	for _, code := range codes {
		if t := tables[code]; t != nil {
			name := t["_name"]
			if name == "" {
				name = code
			}
			result.Languages = append(result.Languages, struct{ Code, Name string }{code, name})
		}
	}
	if requested == "system" || tables[requested] == nil {
		requested = displayLanguage()
	}
	result.Locale = resolveLanguage(requested, codes)
	if tables[result.Locale] == nil {
		result.Locale = "zh-Hans"
	}
	labels := maps.Clone(tables["zh-Hans"])
	maps.Copy(labels, tables["en"])
	chain := []string{}
	for code := result.Locale; tables[code] != nil && !slices.Contains(chain, code); code = tables[code]["_extends"] {
		chain = append(chain, code)
	}
	for _, code := range slices.Backward(chain) {
		maps.Copy(labels, tables[code])
	}
	var desktop map[string]Values
	if err := readJSON(filepath.Join(root, "Config", "desktop.json"), &desktop); err != nil {
		return result, err
	}
	maps.Copy(labels, desktop["en"])
	maps.Copy(labels, desktop[result.Locale])
	result.Labels = labels
	return result, nil
}
func saveSettings(path string, settings map[string]json.RawMessage) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(settings)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func appearance(root string, changes Values) (Result, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return Result{}, err
	}
	path := filepath.Join(base, "TPMSmartCard", "settings.json")
	settings := map[string]json.RawMessage{}
	if err := readJSON(path, &settings); err != nil && !os.IsNotExist(err) {
		return Result{}, err
	}
	if settings == nil {
		return Result{}, errors.New("settings.json: invalid object")
	}
	get := func(key string) string { var v string; _ = json.Unmarshal(settings[key], &v); return v }
	for key, v := range changes {
		switch key {
		case "language":
			if v == "system" {
				delete(settings, key)
				continue
			}
		case "background":
			if v != "" {
				if !filepath.IsAbs(v) || strings.HasPrefix(v, `\\`) || !slices.Contains([]string{".png", ".jpg", ".jpeg"}, strings.ToLower(filepath.Ext(v))) {
					return Result{}, os.ErrInvalid
				}
				info, e := os.Stat(v)
				if e != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
					return Result{}, os.ErrInvalid
				}
			}
		default:
			if !slices.Contains(choices[key], v) {
				return Result{}, os.ErrInvalid
			}
		}
		settings[key], _ = json.Marshal(v)
	}
	lang := get("language")
	if lang == "" {
		lang = "system"
	}
	r, err := loadLabels(root, lang)
	if err != nil {
		return Result{}, err
	}
	if lang != "system" && !slices.ContainsFunc(r.Languages, func(l struct{ Code, Name string }) bool { return l.Code == lang }) {
		if changes["language"] != "" {
			return Result{}, os.ErrInvalid
		}
		lang = "system"
	}
	r.Version = version
	r.Prefs = Values{"language": lang, "background": get("background")}
	for k, options := range choices {
		v := get(k)
		if !slices.Contains(options, v) {
			v = options[0]
		}
		r.Prefs[k] = v
	}
	if _, ok := settings["appearance"]; !ok {
		theme := get("theme")
		if theme == "" {
			theme = os.Getenv("TPMSMART_THEME")
		}
		switch theme {
		case "darkly":
			r.Prefs["appearance"] = "dark"
		case "yeti", "flatly", "cosmo":
			r.Prefs["appearance"] = "light"
		}
	}
	if len(changes) > 0 {
		err = saveSettings(path, settings)
	}
	return r, err
}
