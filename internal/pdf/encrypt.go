package pdf

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/asn1"
	"errors"
	"io"
)

var (
	oidEnvelopedData = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 3}
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidRSAEncryption = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidAES256CBC     = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 1, 42}
)

type publicKeyEncryption struct {
	recipientCMS []byte
	fileKey      []byte
	rand         io.Reader
}

func derLength(n int) []byte {
	if n < 128 {
		return []byte{byte(n)}
	}
	var reverse [8]byte
	i := len(reverse)
	for n > 0 {
		i--
		reverse[i] = byte(n)
		n >>= 8
	}
	out := []byte{byte(0x80 | len(reverse) - i)}
	return append(out, reverse[i:]...)
}

func derValue(tag byte, parts ...[]byte) []byte {
	n := 0
	for _, part := range parts {
		n += len(part)
	}
	out := make([]byte, 0, 1+len(derLength(n))+n)
	out = append(out, tag)
	out = append(out, derLength(n)...)
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

func mustASN1(v any) []byte {
	b, err := asn1.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func randomBytes(r io.Reader, n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

func paddedAES(r io.Reader, key, plain []byte) (iv, encrypted []byte, err error) {
	iv, err = randomBytes(r, aes.BlockSize)
	if err != nil {
		return nil, nil, err
	}
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	padded := make([]byte, len(plain)+padding)
	copy(padded, plain)
	for i := len(plain); i < len(padded); i++ {
		padded[i] = byte(padding)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	encrypted = make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(encrypted, padded)
	return iv, encrypted, nil
}

func recipientCMS(cert *x509.Certificate, seed []byte, r io.Reader) ([]byte, error) {
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("PDF-Zertifikat verwendet keinen RSA-Schlüssel")
	}
	envelopeKey, err := randomBytes(r, 32)
	if err != nil {
		return nil, err
	}
	payload := append(append([]byte{}, seed...), 0xff, 0xff, 0xff, 0xff)
	iv, encryptedPayload, err := paddedAES(r, envelopeKey, payload)
	if err != nil {
		return nil, err
	}
	encryptedKey, err := rsa.EncryptPKCS1v15(r, pub, envelopeKey)
	if err != nil {
		return nil, err
	}
	integerZero := mustASN1(0)
	rsaAlgorithm := derValue(0x30, mustASN1(oidRSAEncryption), []byte{0x05, 0x00})
	issuerAndSerial := derValue(0x30, cert.RawIssuer, mustASN1(cert.SerialNumber))
	recipient := derValue(0x30, integerZero, issuerAndSerial, rsaAlgorithm, derValue(0x04, encryptedKey))
	recipients := derValue(0x31, recipient)
	aesAlgorithm := derValue(0x30, mustASN1(oidAES256CBC), derValue(0x04, iv))
	encryptedContentInfo := derValue(0x30, mustASN1(oidData), aesAlgorithm, derValue(0x80, encryptedPayload))
	enveloped := derValue(0x30, integerZero, recipients, encryptedContentInfo)
	return derValue(0x30, mustASN1(oidEnvelopedData), derValue(0xa0, enveloped)), nil
}

func newPublicKeyEncryption(cert *x509.Certificate, r io.Reader) (*publicKeyEncryption, error) {
	seed, err := randomBytes(r, 20)
	if err != nil {
		return nil, err
	}
	cms, err := recipientCMS(cert, seed, r)
	if err != nil {
		return nil, err
	}
	digest := sha1.New()
	_, _ = digest.Write(seed)
	_, _ = digest.Write(cms)
	return &publicKeyEncryption{recipientCMS: cms, fileKey: digest.Sum(nil)[:16], rand: r}, nil
}

func (e *publicKeyEncryption) encryptObject(number, generation int, plain []byte) ([]byte, error) {
	input := append([]byte{}, e.fileKey...)
	input = append(input,
		byte(number), byte(number>>8), byte(number>>16),
		byte(generation), byte(generation>>8), 's', 'A', 'l', 'T')
	key := md5.Sum(input)
	iv, encrypted, err := paddedAES(e.rand, key[:], plain)
	if err != nil {
		return nil, err
	}
	return append(iv, encrypted...), nil
}
