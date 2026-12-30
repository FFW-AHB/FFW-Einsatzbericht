package pdfidentity

import (
	"crypto/x509/pkix"
	"encoding/asn1"
)

const (
	maxP12Iterations = 1_000_000
	maxP12SaltSize   = 1024
	// One leaf, optional issuer certs and one private key.
	maxVisibleBags = 2 + maxChainLength
)

var (
	oidData           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidEncryptedData  = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 6}
	oidShroudedKeyBag = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 2}
	oidPBKDF2         = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 12}
	oidPBES2          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 13}
	oidPBMAC1         = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 14}
)

type p12ContentInfo struct {
	Type  asn1.ObjectIdentifier
	Value asn1.RawValue `asn1:"tag:0,explicit,optional"`
}

type p12AlgorithmPair struct {
	KDF    pkix.AlgorithmIdentifier
	Scheme pkix.AlgorithmIdentifier
}

// boundedP12 checks work factors in the visible PFX envelope and safe contents
// before handing the input to the decoder. A shrouded key hidden inside an
// encrypted safe is not visible until the library has authenticated/decrypted
// the outer safe; the library does not expose a limit callback for that case.
// This inspection implements no password checking or decryption.
func boundedP12(data []byte) bool {
	var pfx struct {
		Version int
		Safe    p12ContentInfo
		MAC     struct {
			Digest struct {
				Algorithm pkix.AlgorithmIdentifier
				Bytes     []byte
			}
			Salt       []byte
			Iterations int `asn1:"optional,default:1"`
		} `asn1:"optional"`
	}
	if !unmarshalP12(data, &pfx) || pfx.Version != 3 || !pfx.Safe.Type.Equal(oidData) {
		return false
	}
	switch algorithm := pfx.MAC.Digest.Algorithm; {
	case algorithm.Algorithm.Equal(oidPBMAC1):
		if !boundedPBKDF2(algorithm.Parameters.FullBytes) {
			return false
		}
	case len(algorithm.Algorithm) != 0:
		if !boundedWork(pfx.MAC.Iterations, pfx.MAC.Salt) {
			return false
		}
	}
	var safeDER []byte
	var safes []p12ContentInfo
	if !unmarshalP12(pfx.Safe.Value.Bytes, &safeDER) || !unmarshalP12(safeDER, &safes) || len(safes) == 0 || len(safes) > 2 {
		return false
	}
	for _, safe := range safes {
		switch {
		case safe.Type.Equal(oidData):
			var bagDER []byte
			var bags []struct {
				Type  asn1.ObjectIdentifier
				Value asn1.RawValue `asn1:"tag:0,explicit"`
			}
			if !unmarshalP12(safe.Value.Bytes, &bagDER) || !unmarshalP12(bagDER, &bags) || len(bags) > maxVisibleBags {
				return false
			}
			for _, bag := range bags {
				if !bag.Type.Equal(oidShroudedKeyBag) {
					continue
				}
				var info struct {
					Algorithm pkix.AlgorithmIdentifier
					Data      []byte
				}
				if !unmarshalP12(bag.Value.Bytes, &info) || !boundedPBE(info.Algorithm) {
					return false
				}
			}
		case safe.Type.Equal(oidEncryptedData):
			var encrypted struct {
				Version int
				Content struct {
					Type      asn1.ObjectIdentifier
					Algorithm pkix.AlgorithmIdentifier
					Data      []byte `asn1:"tag:0,optional"`
				}
			}
			if !unmarshalP12(safe.Value.Bytes, &encrypted) || !boundedPBE(encrypted.Content.Algorithm) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func boundedPBE(algorithm pkix.AlgorithmIdentifier) bool {
	if algorithm.Algorithm.Equal(oidPBES2) {
		return boundedPBKDF2(algorithm.Parameters.FullBytes)
	}
	// The library's supported legacy PBE schemes use the same parameter shape.
	var params struct {
		Salt       []byte
		Iterations int
	}
	return unmarshalP12(algorithm.Parameters.FullBytes, &params) && boundedWork(params.Iterations, params.Salt)
}

func boundedPBKDF2(parameters []byte) bool {
	var alg p12AlgorithmPair
	var params struct {
		Salt       []byte
		Iterations int
		KeyLength  int `asn1:"optional"`
	}
	return unmarshalP12(parameters, &alg) && alg.KDF.Algorithm.Equal(oidPBKDF2) &&
		unmarshalP12(alg.KDF.Parameters.FullBytes, &params) && params.KeyLength >= 0 && params.KeyLength <= 64 &&
		boundedWork(params.Iterations, params.Salt)
}

func boundedWork(iterations int, salt []byte) bool {
	return iterations >= 1 && iterations <= maxP12Iterations && len(salt) <= maxP12SaltSize
}

func unmarshalP12(data []byte, out any) bool {
	rest, err := asn1.Unmarshal(data, out)
	return err == nil && len(rest) == 0
}
