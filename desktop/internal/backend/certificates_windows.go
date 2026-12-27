package backend

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func signatureAlgorithmName(alg x509.SignatureAlgorithm) string {
	switch alg {
	case x509.MD2WithRSA:
		return "MD2withRSA"
	case x509.MD5WithRSA:
		return "MD5withRSA"
	case x509.SHA1WithRSA:
		return "SHA1withRSA"
	case x509.SHA256WithRSA:
		return "SHA256withRSA"
	case x509.SHA384WithRSA:
		return "SHA384withRSA"
	case x509.SHA512WithRSA:
		return "SHA512withRSA"
	case x509.DSAWithSHA1:
		return "DSAwithSHA1"
	case x509.DSAWithSHA256:
		return "DSAwithSHA256"
	case x509.ECDSAWithSHA1:
		return "ECDSAwithSHA1"
	case x509.ECDSAWithSHA256:
		return "ECDSAwithSHA256"
	case x509.ECDSAWithSHA384:
		return "ECDSAwithSHA384"
	case x509.ECDSAWithSHA512:
		return "ECDSAwithSHA512"
	case x509.SHA256WithRSAPSS:
		return "SHA256withRSA-PSS"
	case x509.SHA384WithRSAPSS:
		return "SHA384withRSA-PSS"
	case x509.SHA512WithRSAPSS:
		return "SHA512withRSA-PSS"
	case x509.PureEd25519:
		return "Ed25519"
	}
	return alg.String()
}

func digestAlgorithmName(alg x509.SignatureAlgorithm) string {
	switch alg {
	case x509.MD2WithRSA:
		return "MD2"
	case x509.MD5WithRSA:
		return "MD5"
	case x509.SHA1WithRSA, x509.DSAWithSHA1, x509.ECDSAWithSHA1:
		return "SHA-1"
	case x509.SHA256WithRSA, x509.DSAWithSHA256, x509.ECDSAWithSHA256, x509.SHA256WithRSAPSS:
		return "SHA-256"
	case x509.SHA384WithRSA, x509.ECDSAWithSHA384, x509.SHA384WithRSAPSS:
		return "SHA-384"
	case x509.SHA512WithRSA, x509.ECDSAWithSHA512, x509.SHA512WithRSAPSS, x509.PureEd25519:
		return "SHA-512"
	}
	return ""
}

func publicKeyBits(key any) int {
	switch pub := key.(type) {
	case *rsa.PublicKey:
		return pub.N.BitLen()
	case *ecdsa.PublicKey:
		return pub.Curve.Params().BitSize
	case ed25519.PublicKey:
		return len(pub) * 8
	}
	return 0
}

func identity(fields Values, prefix string, name pkix.Name) {
	fields[prefix+"name"] = name.CommonName
	for k, v := range map[string][]string{"code": name.Country, "area": name.Province, "city": name.Locality, "on_t": name.Organization, "ou_t": name.OrganizationalUnit} {
		fields[prefix+k] = strings.Join(v, ", ")
	}
}
func certificateFields(it *Item, raw []byte) error {
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" {
		return errors.New("X.509: invalid PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	f := it.Fields
	it.Kind = "cert"
	if cert.Subject.CommonName != "" {
		it.Name = cert.Subject.CommonName
	}
	it.Expiry = cert.NotAfter.Local().Format("2006-01-02 15:04")
	f["cert_name"] = it.Name
	f["cert_uuid"] = strings.ToUpper(cert.SerialNumber.Text(16))
	f["cert_type"] = cert.SignatureAlgorithm.String()
	f["cert_sig_alg"] = signatureAlgorithmName(cert.SignatureAlgorithm)
	f["cert_digest_alg"] = digestAlgorithmName(cert.SignatureAlgorithm)
	f["cert_pub_alg"] = cert.PublicKeyAlgorithm.String()
	if bits := publicKeyBits(cert.PublicKey); bits > 0 {
		f["cert_pub_bits"] = strconv.Itoa(bits)
	}
	f["cert_open"] = cert.NotBefore.Local().Format("2006-01-02 15:04")
	f["cert_stop"] = it.Expiry
	f["is_ca_cert"] = strconv.FormatBool(cert.IsCA)
	f["is_expired"] = strconv.FormatBool(time.Now().After(cert.NotAfter))
	// SHA-1 仅展示 Windows 证书指纹，不作为信任判据。
	sum := sha1.Sum(cert.Raw)
	sha := sha256.Sum256(cert.Raw)
	f["cert_sha1"] = fmt.Sprintf("% X", sum[:])
	f["fingerprint_sha256"] = fmt.Sprintf("% X", sha[:])
	f["key_identy"] = fmt.Sprintf("% X", cert.AuthorityKeyId)
	f["sub_identy"] = fmt.Sprintf("% X", cert.SubjectKeyId)
	identity(f, "user_", cert.Subject)
	identity(f, "last_", cert.Issuer)
	for _, attr := range cert.Subject.Names {
		if attr.Type.String() == "0.9.2342.19200300.100.1.1" {
			f["uid_serial"] = fmt.Sprint(attr.Value)
		}
	}
	var uses, extra, policies, san, authority []string
	usageNames := []string{"Digital Signature", "Content Commitment", "Key Encipherment", "Data Encipherment", "Key Agreement", "Certificate Sign", "CRL Sign", "Encipher Only", "Decipher Only"}
	usageTokens := []string{"digital_signature", "content_commitment", "key_encipherment", "data_encipherment", "key_agreement", "cert_sign", "crl_sign", "encipher_only", "decipher_only"}
	var usageCodes []string
	for i, label := range usageNames {
		if cert.KeyUsage&(1<<i) != 0 {
			uses = append(uses, label)
			usageCodes = append(usageCodes, usageTokens[i])
		}
	}
	if len(uses) > 0 {
		f["key_usages"] = strings.Join(uses, ", ")
		f["key_usage_codes"] = strings.Join(usageCodes, ",")
	}
	names := []string{"Any", "Server Authentication", "Client Authentication", "Code Signing", "Email Protection", "IPsec End System", "IPsec Tunnel", "IPsec User", "Time Stamping", "OCSP Signing", "Microsoft SGC", "Netscape SGC", "Microsoft Commercial Code Signing", "Microsoft Kernel Code Signing"}
	extCodes := []string{"any", "server_auth", "client_auth", "code_signing", "email_protection", "ipsec_end_system", "ipsec_tunnel", "ipsec_user", "time_stamping", "ocsp_signing", "microsoft_sgc", "netscape_sgc", "microsoft_commercial_code_signing", "microsoft_kernel_code_signing"}
	var extraCodes []string
	for _, u := range cert.ExtKeyUsage {
		if int(u) < len(names) {
			extra = append(extra, names[u])
			extraCodes = append(extraCodes, extCodes[u])
		} else {
			extra = append(extra, fmt.Sprint(u))
			extraCodes = append(extraCodes, fmt.Sprintf("unknown_eku_%d", int(u)))
		}
	}
	for _, oid := range cert.UnknownExtKeyUsage {
		extra = append(extra, oid.String())
		extraCodes = append(extraCodes, "oid:"+oid.String())
	}
	if len(extraCodes) > 0 {
		f["ext_key_usage_codes"] = strings.Join(extraCodes, ",")
	}
	for _, oid := range cert.Policies {
		policies = append(policies, oid.String())
	}
	for _, v := range cert.DNSNames {
		san = append(san, "DNS: "+v)
	}
	for _, v := range cert.EmailAddresses {
		san = append(san, "Email: "+v)
	}
	for _, v := range cert.IPAddresses {
		san = append(san, "IP: "+v.String())
	}
	for _, v := range cert.URIs {
		san = append(san, "URI: "+v.String())
	}
	for _, v := range cert.OCSPServer {
		authority = append(authority, "OCSP: "+v)
	}
	for _, v := range cert.IssuingCertificateURL {
		authority = append(authority, "CA: "+v)
	}
	f["subject_alt_names"] = strings.Join(san, "\n")
	f["authority_access"] = strings.Join(authority, "\n")
	f["crl_distribution"] = strings.Join(cert.CRLDistributionPoints, "\n")
	f["cer_policy"] = strings.Join(policies, "\n")
	f["sub_usages"] = strings.Join(extra, ", ")
	f["public_key"] = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: cert.RawSubjectPublicKeyInfo}))
	f["full_pem"] = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
	var text strings.Builder
	fmt.Fprintf(&text, "X.509 v%d\n%s\n%s\n%s / %s\n%s\n%s\n%s\n%s\n", cert.Version, cert.Subject, cert.Issuer, cert.PublicKeyAlgorithm, cert.SignatureAlgorithm, f["subject_alt_names"], f["key_usages"], f["sub_usages"], f["authority_access"])
	for _, ext := range cert.Extensions {
		fmt.Fprintf(&text, "\n%s  critical=%t\n% X\n", ext.Id, ext.Critical, ext.Value)
	}
	fmt.Fprintf(&text, "\n%s\n% X", cert.SignatureAlgorithm, cert.Signature)
	f["extensions"] = text.String()
	return nil
}
func viewCertificate(der []byte) error {
	if len(der) == 0 {
		return os.ErrInvalid
	}
	context, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING, &der[0], uint32(len(der)))
	if err != nil {
		return err
	}
	defer windows.CertFreeCertificateContext(context)
	view := windows.NewLazySystemDLL("cryptui.dll").NewProc("CryptUIDlgViewContext")
	if err := view.Find(); err != nil {
		return err
	}
	ok, _, e := view.Call(1, uintptr(unsafe.Pointer(context)), 0, 0, 0, 0)
	if ok == 0 {
		return e
	}
	return nil
}
func (c *Client) certificateAction(method string, p Values) error {
	for _, it := range c.items {
		if it.Kind != "cert" || it.ID != p["id"] || it.Card != p["card"] {
			continue
		}
		raw := []byte(it.Fields["full_pem"])
		block, _ := pem.Decode(raw)
		if block == nil {
			return os.ErrInvalid
		}
		if method == "view" {
			return viewCertificate(block.Bytes)
		}
		path := p["path"]
		if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".crt") {
			return os.ErrInvalid
		}
		if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
			return os.ErrInvalid
		}
		return os.WriteFile(path, raw, 0600)
	}
	return errors.New(c.labels["msg_cert_out_ft_none"])
}
