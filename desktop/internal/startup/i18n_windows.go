package startup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var languageOrder = []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "fr", "de", "es", "it", "pt", "ru"}

var languageAliases = map[string]string{
	"zh": "zh-Hans", "zh-cn": "zh-Hans", "zh-sg": "zh-Hans", "zh-my": "zh-Hans",
	"zh-hans": "zh-Hans", "cn": "zh-Hans", "chs": "zh-Hans", "chinese": "zh-Hans",
	"zh-tw": "zh-Hant", "zh-hk": "zh-Hant", "zh-mo": "zh-Hant", "zh-hant": "zh-Hant", "cht": "zh-Hant",
	"ja-jp": "ja", "jp": "ja",
	"ko-kr": "ko", "kr": "ko",
	"en-us": "en", "en-gb": "en", "en-au": "en", "en-ca": "en",
	"fr-fr": "fr", "fr-ca": "fr",
	"de-de": "de", "de-at": "de", "de-ch": "de",
	"es-es": "es", "es-mx": "es", "es-ar": "es",
	"it-it": "it",
	"pt-br": "pt", "pt-pt": "pt",
	"ru-ru": "ru",
}

func normalizeLanguage(raw string) string {
	text := strings.TrimSpace(strings.ReplaceAll(raw, "_", "-"))
	if text == "" {
		return ""
	}
	text = strings.ToLower(text)
	if code, ok := languageAliases[text]; ok {
		return code
	}
	for _, known := range languageOrder {
		if strings.ToLower(known) == text {
			return known
		}
	}
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == '-' })
	if len(parts) == 0 {
		return ""
	}
	base := parts[0]
	if len(parts) == 1 {
		if code, ok := languageAliases[base]; ok {
			return code
		}
		return base
	}
	if base == "zh" {
		switch parts[1] {
		case "tw", "hk", "mo", "hant":
			return "zh-Hant"
		default:
			return "zh-Hans"
		}
	}
	if code, ok := languageAliases[text]; ok {
		return code
	}
	return base + "-" + strings.ToUpper(parts[1])
}

type translator struct {
	labels map[string]string
}

func newTranslator(root string) translator {
	chain := fallbackChain(currentLanguage(root))
	labels := map[string]string{}
	for i := len(chain) - 1; i >= 0; i-- {
		for key, value := range loadLocale(root, chain[i], map[string]bool{}) {
			labels[key] = value
		}
	}
	return translator{labels: labels}
}

func (t translator) t(key string) string {
	if value, ok := t.labels[key]; ok {
		return value
	}
	return key
}

func (t translator) tp(key string, args ...string) string {
	return formatLabel(t.t(key), args)
}

func fallbackChain(code string) []string {
	chain := []string{}
	add := func(candidate string) {
		candidate = normalizeLanguage(candidate)
		if candidate == "" {
			return
		}
		for _, existing := range chain {
			if existing == candidate {
				return
			}
		}
		chain = append(chain, candidate)
	}
	normalized := normalizeLanguage(code)
	add(normalized)
	if strings.HasPrefix(normalized, "zh") {
		if strings.HasPrefix(normalized, "zh-Hant") {
			add("zh-Hans")
		} else {
			add("zh-Hant")
		}
	}
	if base, _, ok := strings.Cut(normalized, "-"); ok {
		add(base)
	}
	add("en")
	add("zh-Hans")
	return chain
}

func formatLabel(template string, args []string) string {
	if len(args) == 0 {
		return template
	}
	count := 0
	for i := 0; i < len(template); i++ {
		if template[i] != '%' {
			continue
		}
		if i+1 >= len(template) {
			return template
		}
		switch template[i+1] {
		case '%':
			i++
		case 's':
			count++
			i++
		default:
			return template
		}
	}
	if count != len(args) {
		return template
	}
	var builder strings.Builder
	index := 0
	for i := 0; i < len(template); i++ {
		if template[i] == '%' && i+1 < len(template) {
			if template[i+1] == '%' {
				builder.WriteByte('%')
				i++
				continue
			}
			if template[i+1] == 's' {
				builder.WriteString(args[index])
				index++
				i++
				continue
			}
		}
		builder.WriteByte(template[i])
	}
	return builder.String()
}

func currentLanguage(root string) string {
	if saved := settingsString("language"); saved != "" {
		if code := normalizeLanguage(saved); code != "" && localeExists(root, code) {
			return code
		}
	}
	if detected := detectSystemLanguage(); detected != "" && localeExists(root, detected) {
		return detected
	}
	return "zh-Hans"
}

func detectSystemLanguage() string {
	if explicit := os.Getenv("TPMSMART_LANG"); explicit != "" {
		if code := normalizeLanguage(explicit); code != "" {
			return code
		}
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	procDefaultLang := kernel.NewProc("GetUserDefaultUILanguage")
	procLocaleName := kernel.NewProc("LCIDToLocaleName")
	id, _, _ := procDefaultLang.Call()
	var buf [85]uint16
	procLocaleName.Call(id, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	name := windows.UTF16ToString(buf[:])
	if strings.TrimSpace(name) == "" {
		return ""
	}
	return normalizeLanguage(name)
}

func localePath(root, code string) string {
	code = normalizeLanguage(code)
	if code == "" {
		return ""
	}
	return filepath.Join(root, "Config", "locales", code+".json")
}

func localeExists(root, code string) bool {
	return isFile(localePath(root, code))
}

func loadLocale(root, code string, seen map[string]bool) map[string]string {
	code = normalizeLanguage(code)
	if code == "" || seen[code] {
		return nil
	}
	seen[code] = true
	defer delete(seen, code)
	data, err := os.ReadFile(localePath(root, code))
	if err != nil {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	merged := map[string]string{}
	if parentRaw, ok := raw["_extends"]; ok {
		var parent string
		if json.Unmarshal(parentRaw, &parent) == nil {
			if parentCode := normalizeLanguage(parent); parentCode != "" && parentCode != code {
				for key, value := range loadLocale(root, parentCode, seen) {
					merged[key] = value
				}
			}
		}
	}
	for key, valueRaw := range raw {
		if key == "_extends" {
			continue
		}
		var text string
		if json.Unmarshal(valueRaw, &text) == nil {
			merged[key] = text
			continue
		}
		var parts []any
		if json.Unmarshal(valueRaw, &parts) == nil {
			var builder strings.Builder
			for _, item := range parts {
				if itemText, ok := item.(string); ok {
					builder.WriteString(itemText)
				} else {
					builder.WriteString(fmt.Sprint(item))
				}
			}
			merged[key] = builder.String()
		}
	}
	return merged
}

func settingsPath() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		if home, err := os.UserHomeDir(); err == nil {
			base = filepath.Join(home, ".config")
		}
	}
	return filepath.Join(base, "TPMSmartCard", "settings.json")
}

func readUserSettings() map[string]any {
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		return nil
	}
	var settings map[string]any
	if json.Unmarshal(data, &settings) != nil {
		return nil
	}
	return settings
}

func settingsString(key string) string {
	settings := readUserSettings()
	if settings == nil {
		return ""
	}
	text, _ := settings[key].(string)
	return text
}

func builtinEnabled() bool {
	settings := readUserSettings()
	if settings == nil {
		return false
	}
	return truthy(settings["ssh_agent_builtin"])
}

func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0
	default:
		return true
	}
}
