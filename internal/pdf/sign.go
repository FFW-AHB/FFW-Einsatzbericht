package pdf

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
)

var (
	ErrSigning    = errors.New("PDF-Signatur fehlgeschlagen")
	ErrEncryption = errors.New("PDF-Verschlüsselung fehlgeschlagen")
)

// SigningIdentity contains the leaf certificate, its private signing key and
// any additional certificates to embed. It is independent of the PDF recipient.
type SigningIdentity struct {
	Certificate *x509.Certificate
	Key         crypto.Signer
	Chain       []*x509.Certificate
}

// RenderTemplateSecured renders a PDF in memory. A non-nil recipient enables
// PDF-native public-key encryption; a non-nil signer adds an offline PAdES B-B
// signature using RSA or ECDSA with SHA-256. If both are given the signature
// covers the encrypted PDF. Security failures never return a fallback PDF.
func RenderTemplateSecured(r *model.Report, t *reporttemplate.Template, logo []byte, name string, photoPath func(string) string, recipient *x509.Certificate, signer *SigningIdentity) ([]byte, error) {
	var crypt *publicKeyEncryption
	if recipient != nil {
		cert, err := x509.ParseCertificate(recipient.Raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrEncryption, err)
		}
		pub, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok || pub.N.BitLen() < 2048 {
			return nil, fmt.Errorf("%w: RSA-Schlüssel mit mindestens 2048 Bit erforderlich", ErrEncryption)
		}
		if cert.KeyUsage != 0 && cert.KeyUsage&x509.KeyUsageKeyEncipherment == 0 {
			return nil, fmt.Errorf("%w: Zertifikat nicht zur Schlüsselverschlüsselung freigegeben", ErrEncryption)
		}
		// The caller decides whether to use a technically usable recipient
		// certificate outside its validity interval.
		crypt, err = newPublicKeyEncryption(cert, rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrEncryption, err)
		}
	}
	var prepared *pdfSigner
	if signer != nil {
		var err error
		prepared, err = prepareSigner(signer)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSigning, err)
		}
	}
	return renderTemplatePDF(r, t, logo, name, photoPath, crypt, prepared)
}

var (
	oidSignedData           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidContentType          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidSigningCertificateV2 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47}
	oidSHA256               = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidECDSAWithSHA256      = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
)

type pdfSigner struct {
	key          crypto.Signer
	cert         *x509.Certificate
	certificates [][]byte
	algorithm    []byte
	verifyAlg    x509.SignatureAlgorithm
	capacity     int
}

func prepareSigner(identity *SigningIdentity) (*pdfSigner, error) {
	if identity.Certificate == nil || identity.Key == nil {
		return nil, errors.New("Signaturzertifikat oder Schlüssel fehlt")
	}
	if key := reflect.ValueOf(identity.Key); key.Kind() == reflect.Pointer && key.IsNil() {
		return nil, errors.New("Signaturschlüssel fehlt")
	}
	cert, err := x509.ParseCertificate(identity.Certificate.Raw)
	if err != nil {
		return nil, err
	}
	if cert.KeyUsage != 0 && cert.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageContentCommitment) == 0 {
		return nil, errors.New("Zertifikat nicht zum Signieren freigegeben")
	}
	s := &pdfSigner{key: identity.Key, cert: cert, certificates: [][]byte{cert.Raw}}
	// Besides the certificates themselves, reserve space for the issuer name
	// (used twice), the maximum signature size and fixed ASN.1 overhead.
	s.capacity = len(cert.Raw) + 2*len(cert.RawIssuer) + 4096
	switch public := cert.PublicKey.(type) {
	case *rsa.PublicKey:
		if public.N.BitLen() < 2048 {
			return nil, errors.New("RSA-Signaturschlüssel ist kürzer als 2048 Bit")
		}
		s.capacity += public.Size()
		s.algorithm = derValue(0x30, mustASN1(oidRSAEncryption), mustASN1(asn1.NullRawValue))
		s.verifyAlg = x509.SHA256WithRSA
	case *ecdsa.PublicKey:
		s.algorithm = derValue(0x30, mustASN1(oidECDSAWithSHA256))
		s.verifyAlg = x509.ECDSAWithSHA256
	default:
		return nil, errors.New("Signaturschlüssel muss RSA oder ECDSA verwenden")
	}
	certPublic, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return nil, err
	}
	keyPublic, err := x509.MarshalPKIXPublicKey(identity.Key.Public())
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(certPublic, keyPublic) {
		return nil, errors.New("Signaturschlüssel passt nicht zum Zertifikat")
	}
	seen := map[string]bool{string(cert.Raw): true}
	for _, c := range identity.Chain {
		if c == nil {
			return nil, errors.New("Zertifikat in Signaturkette fehlt")
		}
		if seen[string(c.Raw)] {
			continue
		}
		parsed, err := x509.ParseCertificate(c.Raw)
		if err != nil {
			return nil, err
		}
		seen[string(parsed.Raw)] = true
		s.certificates = append(s.certificates, parsed.Raw)
		s.capacity += len(parsed.Raw)
	}
	slices.SortFunc(s.certificates, bytes.Compare) // DER SET OF CertificateChoices
	return s, nil
}

// detachedCMS builds the RFC 5652 SignedData envelope and the RFC 5035
// SigningCertificateV2 attribute. The actual signature uses crypto.Signer and
// Go's standard crypto implementations; no certificate trust decision is made.
func (s *pdfSigner) detachedCMS(documentHash []byte) ([]byte, error) {
	serial, err := asn1.Marshal(s.cert.SerialNumber)
	if err != nil {
		return nil, err
	}
	issuerAndSerial := derValue(0x30, s.cert.RawIssuer, serial)
	issuerSerial := derValue(0x30, derValue(0x30, derValue(0xa4, s.cert.RawIssuer)), serial)
	certHash := sha256.Sum256(s.cert.Raw)
	// ESSCertIDv2 defaults hashAlgorithm to SHA-256; omit that DER default.
	essCert := derValue(0x30, derValue(0x04, certHash[:]), issuerSerial)
	ess := derValue(0x30, derValue(0x30, essCert))
	attr := func(oid asn1.ObjectIdentifier, value []byte) []byte {
		return derValue(0x30, mustASN1(oid), derValue(0x31, value))
	}
	attrs := [][]byte{
		attr(oidContentType, mustASN1(oidData)),
		attr(oidMessageDigest, derValue(0x04, documentHash)),
		attr(oidSigningCertificateV2, ess),
	}
	slices.SortFunc(attrs, bytes.Compare) // DER SET OF Attribute
	// The signature is over a universal SET tag, not the [0] IMPLICIT tag
	// used to store signedAttrs in SignerInfo (RFC 5652, section 5.4).
	signedAttrs := derValue(0x31, attrs...)
	hash := sha256.Sum256(signedAttrs)
	signature, err := s.key.Sign(rand.Reader, hash[:], crypto.SHA256)
	if err != nil {
		return nil, err
	}
	if err := s.cert.CheckSignature(s.verifyAlg, signedAttrs, signature); err != nil {
		return nil, err
	}
	version := mustASN1(1)
	digest := derValue(0x30, mustASN1(oidSHA256))
	signerInfo := derValue(0x30, version, issuerAndSerial, digest, derValue(0xa0, attrs...), s.algorithm, derValue(0x04, signature))
	signedData := derValue(0x30, version, derValue(0x31, digest), derValue(0x30, mustASN1(oidData)),
		derValue(0xa0, s.certificates...), derValue(0x31, signerInfo))
	return derValue(0x30, mustASN1(oidSignedData), derValue(0xa0, signedData)), nil
}

const signatureRangePlaceholder = "0000000000 0000000000 0000000000 0000000000"

type signaturePlaceholder struct {
	object      int
	byteRange   int // offset within the object body
	contents    int // offset of '<' within the object body
	contentsEnd int // offset just after '>' within the object body
}

func (s *pdfSigner) addField(d *doc, at time.Time, metadata signatureMetadata) (signaturePlaceholder, error) {
	// Signature /Contents is expressly exempt from PDF string encryption.
	// Ordinary strings, including signature metadata, must be encrypted normally.
	pdfString := func(number int, value string, unicode bool) (string, error) {
		data := []byte(value)
		if unicode {
			// A UTF-16BE BOM identifies a Unicode PDF text string.
			data = []byte{0xfe, 0xff}
			for _, unit := range utf16.Encode([]rune(value)) {
				data = append(data, byte(unit>>8), byte(unit))
			}
		}
		if d.crypt == nil {
			if unicode {
				return "<" + hex.EncodeToString(data) + ">", nil
			}
			return "(" + pdfText(value) + ")", nil
		}
		data, err := d.crypt.encryptObject(number, 0, data)
		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrEncryption, err)
		}
		return "<" + hex.EncodeToString(data) + ">", nil
	}
	sigID := len(d.objs) + 1
	widgetID := sigID + 1
	date, err := pdfString(sigID, "D:"+at.UTC().Format("20060102150405")+"Z", false)
	if err != nil {
		return signaturePlaceholder{}, err
	}
	fieldName, err := pdfString(widgetID, "Signature1", false)
	if err != nil {
		return signaturePlaceholder{}, err
	}
	var body strings.Builder
	fmt.Fprintf(&body, "<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /ETSI.CAdES.detached /M %s", date)
	name := strings.TrimSpace(s.cert.Subject.CommonName)
	if name == "" {
		name = s.cert.Subject.String()
	}
	for _, entry := range []struct{ key, value string }{
		{"Name", name}, {"ContactInfo", metadata.contact},
		{"Reason", metadata.reason}, {"Location", metadata.location},
	} {
		if entry.value == "" {
			continue
		}
		value, err := pdfString(sigID, entry.value, true)
		if err != nil {
			return signaturePlaceholder{}, err
		}
		fmt.Fprintf(&body, " /%s %s", entry.key, value)
	}
	body.WriteString(" /ByteRange [")
	p := signaturePlaceholder{object: sigID, byteRange: body.Len()}
	body.WriteString(signatureRangePlaceholder + "] /Contents ")
	p.contents = body.Len()
	body.WriteString("<" + strings.Repeat("0", 2*s.capacity) + ">")
	p.contentsEnd = body.Len()
	body.WriteString(" >>")
	d.obj([]byte(body.String()))
	firstPage := d.pages[0]
	d.obj(fmt.Appendf(nil, "<< /Type /Annot /Subtype /Widget /FT /Sig /Rect [0 0 0 0] /F 132 /P %d 0 R /T %s /V %d 0 R >>", firstPage, fieldName, sigID))
	d.objs[firstPage-1] = fmt.Appendf(d.objs[firstPage-1][:len(d.objs[firstPage-1])-2], "/Annots [%d 0 R] >>", widgetID)
	d.objs[0] = fmt.Appendf(nil, "<< /Type /Catalog /Pages 2 0 R /Extensions << /ESIC << /BaseVersion /1.7 /ExtensionLevel 2 >> >> /AcroForm << /SigFlags 3 /Fields [%d 0 R] >> >>", widgetID)
	return p, nil
}

func (s *pdfSigner) fillSignature(raw []byte, start int, p signaturePlaceholder) error {
	contents, end := start+p.contents, start+p.contentsEnd
	// Use spaces for padding and keep all object offsets unchanged. The only
	// unsigned gap is the Contents hex string, including its delimiters.
	ranges := fmt.Sprintf("%10d %10d %10d %10d", 0, contents, end, len(raw)-end)
	if len(ranges) != len(signatureRangePlaceholder) {
		return errors.New("PDF zu groß für den Signatur-ByteRange")
	}
	copy(raw[start+p.byteRange:], ranges)
	hash := sha256.New()
	hash.Write(raw[:contents])
	hash.Write(raw[end:])
	cms, err := s.detachedCMS(hash.Sum(nil))
	if err != nil {
		return err
	}
	if hex.EncodedLen(len(cms)) > end-contents-2 {
		return errors.New("CMS-Signatur ist größer als der reservierte PDF-Bereich")
	}
	hex.Encode(raw[contents+1:end-1], cms)
	return nil
}
