package webapp

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"ffw-einsatzbericht/internal/model"
)

func TestPDFSecuritySwitchesDefaultOnAndPreserveExplicitOff(t *testing.T) {
	var settings model.Settings
	if err := json.Unmarshal([]byte(`{"ersteller":"Testperson"}`), &settings); err != nil {
		t.Fatal(err)
	}
	if !settings.EncryptPDF() || !settings.SignPDF() {
		t.Fatal("legacy settings must default to both protections")
	}
	var update settingsImport
	if err := json.Unmarshal([]byte(`{"pdfEncryptionEnabled":false}`), &update); err != nil {
		t.Fatal(err)
	}
	settings = applySettingsImport(settings, update)
	if settings.EncryptPDF() || !settings.SignPDF() {
		t.Fatal("encryption toggle changed the wrong setting")
	}
	if err := json.Unmarshal([]byte(`{"feuerwehrName":"Test"}`), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.EncryptPDF() || !settings.SignPDF() {
		t.Fatal("unrelated data discarded explicit off")
	}
}

func TestPDFSecurityFallbackKeepsOtherProtectionAndDescribesOutput(t *testing.T) {
	encErr, sigErr := errors.New("test encryption failure"), errors.New("test signing failure")
	for _, tc := range []struct {
		name                                       string
		encrypt, sign, failEncryption, failSigning bool
		wantEncrypt, wantSign                      bool
		warned                                     []string
	}{
		{"both", true, true, false, false, true, true, nil},
		{"encryption fails", true, true, true, false, false, true, []string{"encryption.failed"}},
		{"signing fails", true, true, false, true, true, false, []string{"signing.failed"}},
		{"both fail", true, true, true, true, false, false, []string{"encryption.failed", "signing.failed"}},
		{"both off", false, false, false, false, false, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			render := func(encrypt, sign bool) ([]byte, error) {
				if encrypt && tc.failEncryption {
					return nil, encErr
				}
				if sign && tc.failSigning {
					return nil, sigErr
				}
				return []byte("output"), nil
			}
			result, data, err := renderShare(shareResult{Encrypted: tc.encrypt, Signed: tc.sign}, render, encErr, sigErr)
			if err != nil || result.Encrypted != tc.wantEncrypt || result.Signed != tc.wantSign {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			var codes []string
			for _, warning := range result.Warnings {
				codes = append(codes, warning.Code)
			}
			if !reflect.DeepEqual(codes, tc.warned) {
				t.Fatalf("warnings = %+v", result.Warnings)
			}
			if string(data) != "output" {
				t.Fatal("expected output")
			}
		})
	}
	fatal := errors.New("report cannot render")
	_, data, err := renderShare(shareResult{Encrypted: true, Signed: true}, func(bool, bool) ([]byte, error) { return nil, fatal }, encErr, sigErr)
	if data != nil || !errors.Is(err, fatal) {
		t.Fatal("report failure was mistaken for a security downgrade")
	}
}
