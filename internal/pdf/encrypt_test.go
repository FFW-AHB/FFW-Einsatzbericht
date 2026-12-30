package pdf

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"testing"
	"time"
)

func encryptionTestCertificate(t *testing.T) (*x509.Certificate, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(123456), Subject: pkix.Name{CommonName: "PDF-Test"},
		Issuer: pkix.Name{CommonName: "PDF-Test"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageKeyEncipherment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func readDER(t *testing.T, data []byte, wantTag int) (asn1.RawValue, []byte) {
	t.Helper()
	var value asn1.RawValue
	rest, err := asn1.Unmarshal(data, &value)
	if err != nil || value.Tag != wantTag {
		t.Fatalf("DER tag %d: got tag=%d err=%v", wantTag, value.Tag, err)
	}
	return value, rest
}

func decryptTestCMS(t *testing.T, cms []byte, private *rsa.PrivateKey) []byte {
	t.Helper()
	outer, rest := readDER(t, cms, asn1.TagSequence)
	if len(rest) != 0 {
		t.Fatal("trailing CMS data")
	}
	_, contentRest := readDER(t, outer.Bytes, asn1.TagOID)
	explicit, _ := readDER(t, contentRest, 0)
	enveloped, _ := readDER(t, explicit.Bytes, asn1.TagSequence)
	_, edRest := readDER(t, enveloped.Bytes, asn1.TagInteger)
	recipients, edRest := readDER(t, edRest, asn1.TagSet)
	recipient, _ := readDER(t, recipients.Bytes, asn1.TagSequence)
	_, riRest := readDER(t, recipient.Bytes, asn1.TagInteger)
	_, riRest = readDER(t, riRest, asn1.TagSequence)
	_, riRest = readDER(t, riRest, asn1.TagSequence)
	encryptedKey, _ := readDER(t, riRest, asn1.TagOctetString)
	envelopeKey, err := rsa.DecryptPKCS1v15(rand.Reader, private, encryptedKey.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	encryptedInfo, _ := readDER(t, edRest, asn1.TagSequence)
	_, infoRest := readDER(t, encryptedInfo.Bytes, asn1.TagOID)
	algorithm, infoRest := readDER(t, infoRest, asn1.TagSequence)
	_, algorithmRest := readDER(t, algorithm.Bytes, asn1.TagOID)
	iv, _ := readDER(t, algorithmRest, asn1.TagOctetString)
	ciphertext, _ := readDER(t, infoRest, 0)
	block, err := aes.NewCipher(envelopeKey)
	if err != nil {
		t.Fatal(err)
	}
	plain := make([]byte, len(ciphertext.Bytes))
	cipher.NewCBCDecrypter(block, iv.Bytes).CryptBlocks(plain, ciphertext.Bytes)
	padding := int(plain[len(plain)-1])
	return plain[:len(plain)-padding]
}

func TestPublicKeyEncryptionEnvelopeAndObjectCipher(t *testing.T) {
	cert, private := encryptionTestCertificate(t)
	e, err := newPublicKeyEncryption(cert, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	envelope := decryptTestCMS(t, e.recipientCMS, private)
	if len(envelope) != 24 || !bytes.Equal(envelope[20:], []byte{0xff, 0xff, 0xff, 0xff}) {
		t.Fatalf("unexpected CMS payload: %x", envelope)
	}
	wantFileKey := sha1.Sum(append(append([]byte{}, envelope[:20]...), e.recipientCMS...))
	if !bytes.Equal(e.fileKey, wantFileKey[:16]) {
		t.Fatal("wrong PDF file key")
	}

	plain := []byte("stream payload")
	encrypted, err := e.encryptObject(17, 0, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encrypted, plain) || len(encrypted)%aes.BlockSize != 0 || len(encrypted) < 32 {
		t.Fatalf("unexpected encrypted object: %x", encrypted)
	}
	objectInput := append(append([]byte{}, e.fileKey...), 17, 0, 0, 0, 0)
	objectInput = append(objectInput, 's', 'A', 'l', 'T')
	objectKey := md5.Sum(objectInput)
	block, err := aes.NewCipher(objectKey[:])
	if err != nil {
		t.Fatal(err)
	}
	decrypted := make([]byte, len(encrypted)-aes.BlockSize)
	cipher.NewCBCDecrypter(block, encrypted[:aes.BlockSize]).CryptBlocks(decrypted, encrypted[aes.BlockSize:])
	padding := int(decrypted[len(decrypted)-1])
	decrypted = decrypted[:len(decrypted)-padding]
	if !bytes.Equal(decrypted, plain) {
		t.Fatalf("object round trip: %q", decrypted)
	}
}
