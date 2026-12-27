package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	b "tpmsmartcard/desktop/internal/backend"
)

// 证书即将过期的橙色提示阈值（天）。
const certExpiryWarnDays = 30

type certExpiryInfo struct {
	label string
	level int // 0 已过期，1 快过期，2 有效
}

func parseCertExpiry(it b.Item) (time.Time, bool) {
	raw := strings.TrimSpace(it.Fields["cert_stop"])
	if raw == "" {
		raw = strings.TrimSpace(it.Expiry)
	}
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02", time.RFC3339} {
		if parsed, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func (a *App) certExpiry(it b.Item) (certExpiryInfo, bool) {
	expiry, ok := parseCertExpiry(it)
	if !ok {
		return certExpiryInfo{}, false
	}
	now := time.Now()
	if !expiry.After(now) {
		days := int(now.Sub(expiry).Hours() / 24)
		label := a.t("cert_expired")
		if days > 0 {
			label = a.format("cert_expired_days", days)
		}
		return certExpiryInfo{label: label, level: 0}, true
	}
	days := int(math.Ceil(expiry.Sub(now).Hours() / 24))
	if days < 1 {
		days = 1
	}
	if days <= certExpiryWarnDays {
		return certExpiryInfo{label: a.format("cert_expiring_days", days), level: 1}, true
	}
	return certExpiryInfo{label: a.format("cert_valid_days", days), level: 2}, true
}

func (a *App) certExpiryText(it b.Item) string {
	if info, ok := a.certExpiry(it); ok {
		return info.label
	}
	return ""
}

func (a *App) expiryColor(level int) c.Color {
	dark := a.cx != nil && a.cx.Dark()
	switch level {
	case 0:
		return a.danger
	case 1:
		if dark {
			return c.RGB(0xffc46b)
		}
		return c.RGB(0xb45309)
	default:
		if dark {
			return c.RGB(0x7ee2a8)
		}
		return c.RGB(0x15803d)
	}
}

func (a *App) expiryBadge(it b.Item, testID string) N {
	info, ok := a.certExpiry(it)
	if !ok {
		return nil
	}
	color := a.expiryColor(info.level)
	pic := lucide.CircleCheck
	switch info.level {
	case 0:
		pic = lucide.CircleAlert
	case 1:
		pic = lucide.ClockAlert
	}
	return box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 4, Padding: c.Symmetric(2, 8), CornerRadius: 12,
		Background: ui.Alpha(color, .12), BorderWidth: 1, BorderColor: ui.Alpha(color, .35), FlexShrink: c.NoShrink},
		glyph(pic, 12, color),
		c.Text{TestID: testID, Content: info.label, Style: S{FontFamily: a.font, FontSize: 12, FontWeight: c.FontWeightSemibold, Color: color}})
}

var certSigAlgorithmNames = map[string]string{
	"MD2-RSA":                   "MD2withRSA",
	"MD5-RSA":                   "MD5withRSA",
	"SHA1-RSA":                  "SHA1withRSA",
	"SHA256-RSA":                "SHA256withRSA",
	"SHA384-RSA":                "SHA384withRSA",
	"SHA512-RSA":                "SHA512withRSA",
	"DSA-SHA1":                  "DSAwithSHA1",
	"DSA-SHA256":                "DSAwithSHA256",
	"ECDSA-SHA1":                "ECDSAwithSHA1",
	"ECDSA-SHA256":              "ECDSAwithSHA256",
	"ECDSA-SHA384":              "ECDSAwithSHA384",
	"ECDSA-SHA512":              "ECDSAwithSHA512",
	"SHA256-RSAPSS":             "SHA256withRSA-PSS",
	"SHA384-RSAPSS":             "SHA384withRSA-PSS",
	"SHA512-RSAPSS":             "SHA512withRSA-PSS",
	"Ed25519":                   "Ed25519",
	"UnknownSignatureAlgorithm": "",
}

func (a *App) certSigAlgorithm(it b.Item) string {
	if value := strings.TrimSpace(it.Fields["cert_sig_alg"]); value != "" {
		return value
	}
	raw := strings.TrimSpace(it.Fields["cert_type"])
	if mapped, ok := certSigAlgorithmNames[raw]; ok {
		return mapped
	}
	return raw
}

func (a *App) certDigestAlgorithm(it b.Item) string {
	if value := strings.TrimSpace(it.Fields["cert_digest_alg"]); value != "" {
		return value
	}
	upper := strings.ToUpper(a.certSigAlgorithm(it))
	switch {
	case strings.Contains(upper, "SHA512") || strings.Contains(upper, "SHA-512"):
		return "SHA-512"
	case strings.Contains(upper, "SHA384") || strings.Contains(upper, "SHA-384"):
		return "SHA-384"
	case strings.Contains(upper, "SHA256") || strings.Contains(upper, "SHA-256"):
		return "SHA-256"
	case strings.Contains(upper, "SHA1") || strings.Contains(upper, "SHA-1"):
		return "SHA-1"
	case strings.Contains(upper, "MD5"):
		return "MD5"
	case strings.Contains(upper, "MD2"):
		return "MD2"
	case strings.Contains(upper, "ED25519"):
		return "SHA-512"
	}
	return ""
}

// certKeyInfo returns public key algorithm, key size and a display label such as "RSA 2048".
func (a *App) certKeyInfo(it b.Item) (alg, bits, display string) {
	alg = strings.TrimSpace(it.Fields["cert_pub_alg"])
	bits = strings.TrimSpace(it.Fields["cert_pub_bits"])
	sign := strings.TrimSpace(it.Fields["cert_sign"])
	parts := strings.Fields(sign)
	if alg == "" && len(parts) > 0 {
		alg = parts[0]
	}
	if bits == "" {
		for _, part := range parts {
			if n, err := strconv.Atoi(part); err == nil && n > 0 {
				bits = strconv.Itoa(n)
				break
			}
		}
	}
	display = strings.TrimSpace(alg + " " + bits)
	if display == "" {
		display = sign
	}
	return alg, bits, display
}

var openscUsageFlags = []struct {
	mask uint32
	key  string
}{
	{0x01, "key_usage_encrypt"},
	{0x02, "key_usage_decrypt"},
	{0x04, "key_usage_sign"},
	{0x08, "key_usage_sign_recover"},
	{0x10, "key_usage_wrap"},
	{0x20, "key_usage_unwrap"},
	{0x40, "key_usage_derive"},
	{0x80, "key_usage_non_repudiation"},
}

var openscUsageTokens = map[string]uint32{
	"encrypt":         0x01,
	"decrypt":         0x02,
	"sign":            0x04,
	"signrecover":     0x08,
	"sign-recover":    0x08,
	"sign_recover":    0x08,
	"wrap":            0x10,
	"unwrap":          0x20,
	"derive":          0x40,
	"nonrepudiation":  0x80,
	"non-repudiation": 0x80,
	"non_repudiation": 0x80,
}

var keyUsageCodeKeys = map[string]string{
	"digital_signature":  "key_usage_digital_signature",
	"content_commitment": "key_usage_content_commitment",
	"non_repudiation":    "key_usage_non_repudiation",
	"key_encipherment":   "key_usage_key_encipherment",
	"data_encipherment":  "key_usage_data_encipherment",
	"key_agreement":      "key_usage_key_agreement",
	"cert_sign":          "key_usage_cert_sign",
	"certificate_sign":   "key_usage_cert_sign",
	"key_cert_sign":      "key_usage_cert_sign",
	"crl_sign":           "key_usage_crl_sign",
	"encipher_only":      "key_usage_encipher_only",
	"decipher_only":      "key_usage_decipher_only",
}

var keyUsageEnglishKeys = map[string]string{
	"digital signature":  "key_usage_digital_signature",
	"content commitment": "key_usage_content_commitment",
	"non repudiation":    "key_usage_non_repudiation",
	"key encipherment":   "key_usage_key_encipherment",
	"data encipherment":  "key_usage_data_encipherment",
	"key agreement":      "key_usage_key_agreement",
	"certificate sign":   "key_usage_cert_sign",
	"key cert sign":      "key_usage_cert_sign",
	"crl sign":           "key_usage_crl_sign",
	"encipher only":      "key_usage_encipher_only",
	"decipher only":      "key_usage_decipher_only",
}

var extUsageCodeKeys = map[string]string{
	"any":                               "ext_usage_any",
	"server_auth":                       "ext_usage_server_auth",
	"client_auth":                       "ext_usage_client_auth",
	"code_signing":                      "ext_usage_code_signing",
	"email_protection":                  "ext_usage_email_protection",
	"ipsec_end_system":                  "ext_usage_ipsec_end_system",
	"ipsec_tunnel":                      "ext_usage_ipsec_tunnel",
	"ipsec_user":                        "ext_usage_ipsec_user",
	"time_stamping":                     "ext_usage_time_stamping",
	"ocsp_signing":                      "ext_usage_ocsp_signing",
	"microsoft_sgc":                     "ext_usage_microsoft_sgc",
	"netscape_sgc":                      "ext_usage_netscape_sgc",
	"microsoft_commercial_code_signing": "ext_usage_microsoft_commercial_code_signing",
	"microsoft_kernel_code_signing":     "ext_usage_microsoft_kernel_code_signing",
}

var extUsageEnglishKeys = map[string]string{
	"any":                               "ext_usage_any",
	"server authentication":             "ext_usage_server_auth",
	"client authentication":             "ext_usage_client_auth",
	"code signing":                      "ext_usage_code_signing",
	"email protection":                  "ext_usage_email_protection",
	"ipsec end system":                  "ext_usage_ipsec_end_system",
	"ipsec tunnel":                      "ext_usage_ipsec_tunnel",
	"ipsec user":                        "ext_usage_ipsec_user",
	"time stamping":                     "ext_usage_time_stamping",
	"ocsp signing":                      "ext_usage_ocsp_signing",
	"microsoft sgc":                     "ext_usage_microsoft_sgc",
	"netscape sgc":                      "ext_usage_netscape_sgc",
	"microsoft commercial code signing": "ext_usage_microsoft_commercial_code_signing",
	"microsoft kernel code signing":     "ext_usage_microsoft_kernel_code_signing",
}

func uniqueLabels(labels []string) []string {
	out := make([]string, 0, len(labels))
	seen := map[string]bool{}
	for _, label := range labels {
		label = strings.TrimSpace(label)
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, label)
	}
	return out
}

// keyUsageLabels turns X.509 key usage codes or raw OpenSC usage text such as
// "[0x06], decrypt, sign" into localized, human-readable labels.
func (a *App) keyUsageLabels(it b.Item) []string {
	var out []string
	if codes := strings.TrimSpace(it.Fields["key_usage_codes"]); codes != "" {
		for _, token := range strings.Split(codes, ",") {
			token = strings.ToLower(strings.TrimSpace(token))
			if token == "" {
				continue
			}
			if key, ok := keyUsageCodeKeys[token]; ok {
				out = append(out, a.t(key))
			} else if oid, ok := strings.CutPrefix(token, "oid:"); ok {
				out = append(out, oid)
			} else {
				out = append(out, a.t("key_usage_other"))
			}
		}
		return uniqueLabels(out)
	}
	raw := strings.TrimSpace(it.Fields["key_usages"])
	if raw == "" {
		raw = strings.TrimSpace(it.Fields["key_usage_raw"])
	}
	if raw == "" {
		return nil
	}
	var flags uint32
	var sawFlags bool
	var direct []string
	for _, part := range strings.Split(raw, ",") {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		lower := strings.ToLower(token)
		if m := statusCodePattern.FindStringSubmatch(token); m != nil {
			if n, err := strconv.ParseUint(m[1], 16, 32); err == nil {
				flags |= uint32(n)
				sawFlags = true
				continue
			}
		}
		if bit, ok := openscUsageTokens[lower]; ok {
			flags |= bit
			sawFlags = true
			continue
		}
		if key, ok := keyUsageEnglishKeys[lower]; ok {
			direct = append(direct, a.t(key))
			continue
		}
		if key, ok := keyUsageCodeKeys[lower]; ok {
			direct = append(direct, a.t(key))
			continue
		}
		direct = append(direct, a.t("key_usage_other"))
	}
	if sawFlags {
		var known uint32
		for _, def := range openscUsageFlags {
			known |= def.mask
			if flags&def.mask != 0 {
				out = append(out, a.t(def.key))
			}
		}
		if flags&^known != 0 {
			out = append(out, a.t("key_usage_other"))
		}
	}
	out = append(out, direct...)
	return uniqueLabels(out)
}

func (a *App) extUsageLabels(it b.Item) []string {
	var out []string
	if codes := strings.TrimSpace(it.Fields["ext_key_usage_codes"]); codes != "" {
		for _, token := range strings.Split(codes, ",") {
			token = strings.TrimSpace(token)
			lower := strings.ToLower(token)
			switch {
			case token == "":
			case extUsageCodeKeys[lower] != "":
				out = append(out, a.t(extUsageCodeKeys[lower]))
			case strings.HasPrefix(token, "oid:"):
				out = append(out, strings.TrimPrefix(token, "oid:"))
			default:
				out = append(out, a.t("key_usage_other"))
			}
		}
		return uniqueLabels(out)
	}
	raw := strings.TrimSpace(it.Fields["sub_usages"])
	if raw == "" {
		return nil
	}
	for _, part := range strings.Split(raw, ",") {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		lower := strings.ToLower(token)
		if key, ok := extUsageEnglishKeys[lower]; ok {
			out = append(out, a.t(key))
		} else if _, err := strconv.Atoi(token); err == nil {
			out = append(out, a.t("key_usage_other"))
		} else {
			out = append(out, token)
		}
	}
	return uniqueLabels(out)
}

func (a *App) certInfoChips(it b.Item, prefix string, bg c.Color) []N {
	var chips []N
	slot := func(name, label, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		chips = append(chips, a.copyChip(prefix+"-chip-"+name, prefix+"-"+name, label, value, nil, bg))
	}
	_, _, keyDisplay := a.certKeyInfo(it)
	slot("key", a.t("cert_sign"), keyDisplay)
	slot("sig", a.t("cert_sig_alg"), a.certSigAlgorithm(it))
	slot("digest", a.t("cert_digest_alg"), a.certDigestAlgorithm(it))
	for i, label := range a.keyUsageLabels(it) {
		name := fmt.Sprintf("usage-%d", i)
		chips = append(chips, a.copyChip(prefix+"-chip-"+name, prefix+"-"+name, "", label, lucide.Tag, bg))
	}
	for i, label := range a.extUsageLabels(it) {
		name := fmt.Sprintf("ext-%d", i)
		chips = append(chips, a.copyChip(prefix+"-chip-"+name, prefix+"-"+name, "", label, lucide.Tag, bg))
	}
	return chips
}

func (a *App) copyChip(testID, copyKey, label, value string, pic symbol, bg c.Color) N {
	icon := lucide.Copy
	if a.copiedField == copyKey {
		icon = lucide.Check
	}
	var children []N
	if pic != nil {
		children = append(children, glyph(pic, 12, a.sub))
	}
	if label != "" {
		children = append(children, c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 12, Color: a.sub, FlexShrink: c.NoShrink}})
	}
	children = append(children,
		c.Text{Content: value, Style: S{FontFamily: a.font, FontSize: 12, FontWeight: c.FontWeightSemibold, Color: a.ink, FlexShrink: c.NoShrink}},
		glyph(icon, 12, a.sub))
	return ui.Press{TestID: testID, Label: a.t("copy") + " · " + value, Tooltip: a.note(a.t("copy") + " · " + value), Disabled: func() bool { return a.busy }, OnPress: func() { a.copyField(copyKey, value) },
		Style:    S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 5, Padding: c.Symmetric(3, 8), CornerRadius: min(a.radius, 8), Background: bg, BorderWidth: 1, BorderColor: a.line, FlexShrink: c.NoShrink},
		Children: children}
}

func (a *App) copyableExpiry(it b.Item, testID, copyKey string) N {
	info, ok := a.certExpiry(it)
	if !ok {
		return nil
	}
	return a.copyNodeWrapped(a.expiryBadge(it, testID), "copy-"+testID, copyKey, info.label)
}

func (a *App) copyNodeWrapped(node N, testID, copyKey, value string) N {
	return ui.Press{TestID: testID, Label: a.t("copy") + " · " + value, Tooltip: a.note(a.t("copy") + " · " + value), Disabled: func() bool { return a.busy }, OnPress: func() { a.copyField(copyKey, value) },
		Style:    S{CornerRadius: min(a.radius, 10), FlexShrink: c.NoShrink},
		Children: []N{node}}
}

func (a *App) usageChips(prefix string, labels []string, bg c.Color) []N {
	var chips []N
	for i, label := range labels {
		name := fmt.Sprintf("%s-%d", prefix, i)
		chips = append(chips, a.copyChip(name, name, "", label, lucide.Tag, bg))
	}
	return chips
}
