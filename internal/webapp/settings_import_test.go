package webapp

import (
	"encoding/json"
	"ffw-einsatzbericht/internal/certificate"
	"ffw-einsatzbericht/internal/model"
	"testing"
)

func TestSettingsImportCertificatePresence(t *testing.T) {
	original := model.Settings{PDFZertifikat: "CERT-ALT"}
	var missing settingsImport
	if err := json.Unmarshal([]byte(`{"feuerwehrName":"Neu"}`), &missing); err != nil {
		t.Fatal(err)
	}
	if got := applySettingsImport(original, missing); got.PDFZertifikat != "CERT-ALT" {
		t.Fatalf("missing certificate key changed value: %#v", got)
	}
	var cleared settingsImport
	if err := json.Unmarshal([]byte(`{"pdfZertifikat":null}`), &cleared); err != nil {
		t.Fatal(err)
	}
	if got := applySettingsImport(original, cleared); got.PDFZertifikat != "" {
		t.Fatalf("null did not clear certificate: %#v", got)
	}
	var replaced settingsImport
	if err := json.Unmarshal([]byte(`{"pdfZertifikat":"CERT-NEU"}`), &replaced); err != nil {
		t.Fatal(err)
	}
	if got := applySettingsImport(original, replaced); got.PDFZertifikat != "CERT-NEU" {
		t.Fatalf("certificate not replaced: %#v", got)
	}
}

func TestSharePolicyWarnsWithoutTurningOffUsableTimeInvalidEncryption(t *testing.T) {
	for _, tc := range []struct {
		state         string
		usable        bool
		wantEncrypted bool
		wantWarning   string
	}{
		{certificate.StateValid, true, true, ""},
		{certificate.StateExpired, true, true, "encryption.expired"},
		{certificate.StateNotYetValid, true, true, "encryption.notYetValid"},
		{certificate.StateMissing, false, false, "encryption.missing"},
		{certificate.StateInvalid, false, false, "encryption.invalid"},
		{pdfDisabled, false, false, ""},
	} {
		t.Run(tc.state, func(t *testing.T) {
			result := initialShare(pdfSecurityStatus{Encryption: certificate.Status{State: tc.state, Usable: tc.usable}, Signing: signingStatus{State: pdfDisabled}})
			if result.Encrypted != tc.wantEncrypted || (tc.wantWarning == "" && len(result.Warnings) != 0) || (tc.wantWarning != "" && (len(result.Warnings) != 1 || result.Warnings[0].Code != tc.wantWarning)) {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}
