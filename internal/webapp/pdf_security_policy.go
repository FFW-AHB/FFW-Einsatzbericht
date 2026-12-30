package webapp

import (
	"errors"
	"slices"
)

type shareWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type shareResult struct {
	Encrypted    bool           `json:"encrypted"`
	Signed       bool           `json:"signed"`
	Shared       bool           `json:"shared"`
	Warnings     []shareWarning `json:"warnings,omitempty"`
	Confirmation string         `json:"confirmation,omitempty"`
}

// Render in memory and describe the actual bytes, including any fallbacks.
// The caller checks confirmation before writing anything for native sharing.
func renderShare(result shareResult, render func(encrypt, sign bool) ([]byte, error), encryptionErr, signingErr error) (shareResult, []byte, error) {
	for {
		data, err := render(result.Encrypted, result.Signed)
		switch {
		case err == nil:
			return result, data, nil
		case result.Encrypted && errors.Is(err, encryptionErr):
			result.Encrypted = false
			for i, warning := range result.Warnings {
				if warning.Code == "encryption.expired" || warning.Code == "encryption.notYetValid" {
					result.Warnings = slices.Delete(result.Warnings, i, i+1)
					break
				}
			}
			result.Warnings = append(result.Warnings, shareWarning{"encryption.failed", "Die Verschlüsselung ist fehlgeschlagen. Der Bericht wird unverschlüsselt geteilt."})
		case result.Signed && errors.Is(err, signingErr):
			result.Signed = false
			result.Warnings = append(result.Warnings, shareWarning{"signing.failed", "Die Signatur ist fehlgeschlagen. Der Bericht wird ohne digitale Signatur geteilt."})
		default:
			return result, nil, err
		}
	}
}
