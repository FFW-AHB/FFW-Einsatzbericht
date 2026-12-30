package pdf

import (
	"bytes"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestPDF(t *testing.T) {
	logo, e := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if e != nil {
		t.Fatal(e)
	}
	for _, typ := range model.Types {
		r := model.New(typ.Key, model.Defaults())
		r.Data["beschreibung"] = strings.Repeat("Test Beschreibung mit Umlauten: äöü. ", 1000)
		r.Data["lage"] = strings.Repeat("Lage Eintreffen. ", 1000)
		base := t.TempDir()
		if dir := os.Getenv("FFW_PDF_SAMPLE_DIR"); dir != "" {
			base = dir
		}
		path := filepath.Join(base, r.Filename())
		if e = Write(path, r, logo, "Feuerwehr Althegnenberg", func(string) string { return "" }); e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(path)
		if e != nil || !bytes.HasPrefix(b, []byte("%PDF-1.4")) || !bytes.Contains(b, []byte("xref")) {
			t.Fatal(e)
		}
		if !bytes.Contains(b, []byte("(FEUERWEHR ALTHEGNENBERG)")) {
			t.Fatal("first PDF header line should contain only the configured Feuerwehr name")
		}
		if typ.Key == "sicherheitswache" && !bytes.Contains(b, []byte("Checkliste Sicherheitswache")) {
			t.Fatal("missing checklist")
		}
	}
}
func TestEncryptedPDFStructure(t *testing.T) {
	logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := encryptionTestCertificate(t)
	if certPath := os.Getenv("FFW_TEST_CERT"); certPath != "" {
		raw, readErr := os.ReadFile(certPath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		block, _ := pem.Decode(raw)
		if block == nil {
			t.Fatal("FFW_TEST_CERT is not PEM")
		}
		cert, err = x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal(err)
		}
	}
	r := model.New("uebung", model.Defaults())
	r.Data["thema"] = "Geheimer Zertifikatstest"
	base := t.TempDir()
	if sampleDir := os.Getenv("FFW_ENCRYPTED_PDF_SAMPLE_DIR"); sampleDir != "" {
		base = sampleDir
		if err = os.MkdirAll(base, 0700); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(base, "encrypted.pdf")
	if err = WriteEncrypted(path, r, logo, "Testfeuerwehr", func(string) string { return "" }, cert); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range [][]byte{
		[]byte("%PDF-1.6"), []byte("/Filter /Adobe.PubSec"), []byte("/SubFilter /adbe.pkcs7.s5"),
		[]byte("/V 4 /P -1"), []byte("/CFM /AESV2 /AuthEvent /DocOpen /Length 128 /Recipients"),
		[]byte("/Encrypt "), []byte("/ID [<"),
	} {
		if !bytes.Contains(data, required) {
			t.Fatalf("encrypted PDF missing %q", required)
		}
	}
	if bytes.Contains(data, []byte("/V 4 /Length")) {
		t.Fatal("V=4 encryption key length belongs to the public-key crypt filter")
	}
	if bytes.Contains(data, []byte("Geheimer Zertifikatstest")) || bytes.Contains(data, []byte("TESTFEUERWEHR")) {
		t.Fatal("encrypted PDF contains plaintext report data")
	}
}

func TestTemplateEncryptedProductionPath(t *testing.T) {
	logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tpl := manager.Core("uebung")
	data := reporttemplate.DefaultsWithContext(tpl, map[string]any{})
	data["thema"], data["datum"] = "Verschlüsselter Vorlagentest", "2026-12-01"
	r := model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}, model.Data(data))
	cert, private := encryptionTestCertificate(t)
	path := filepath.Join(t.TempDir(), "template-encrypted.pdf")
	if err = WriteTemplateEncrypted(path, r, tpl, logo, "Testfeuerwehr", func(string) string { return "" }, cert); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("/Encrypt ")) || bytes.Contains(raw, []byte("Verschlüsselter Vorlagentest")) {
		t.Fatal("production template export is not encrypted")
	}
	match := regexp.MustCompile(`/Recipients \[<([0-9a-f]+)>\]`).FindSubmatch(raw)
	if len(match) != 2 {
		t.Fatal("recipient CMS missing")
	}
	cms, err := hex.DecodeString(string(match[1]))
	if err != nil {
		t.Fatal(err)
	}
	payload := decryptTestCMS(t, cms, private)
	if len(payload) != 24 || !bytes.Equal(payload[20:], []byte{0xff, 0xff, 0xff, 0xff}) {
		t.Fatalf("independent CMS decrypt failed: %x", payload)
	}
}

func pdfBox2Classpath(t *testing.T) string {
	t.Helper()
	for _, command := range []string{"openssl", "javac", "java"} {
		if _, err := exec.LookPath(command); err != nil {
			t.Skipf("%s is unavailable", command)
		}
	}
	home, _ := os.UserHomeDir()
	jars := []string{
		filepath.Join(home, ".m2/repository/org/apache/pdfbox/pdfbox/2.0.24/pdfbox-2.0.24.jar"),
		filepath.Join(home, ".m2/repository/org/apache/pdfbox/fontbox/2.0.24/fontbox-2.0.24.jar"),
		filepath.Join(home, ".m2/repository/commons-logging/commons-logging/1.2/commons-logging-1.2.jar"),
		filepath.Join(home, ".m2/repository/org/bouncycastle/bcprov-jdk18on/1.84/bcprov-jdk18on-1.84.jar"),
		filepath.Join(home, ".m2/repository/org/bouncycastle/bcpkix-jdk18on/1.84/bcpkix-jdk18on-1.84.jar"),
		filepath.Join(home, ".m2/repository/org/bouncycastle/bcutil-jdk18on/1.84/bcutil-jdk18on-1.84.jar"),
	}
	for _, jar := range jars {
		if _, err := os.Stat(jar); err != nil {
			t.Skipf("PDFBox dependency unavailable: %s", jar)
		}
	}
	return strings.Join(jars, string(os.PathListSeparator))
}

func TestTemplateEncryptedOpensWithExternalPDFBox(t *testing.T) {
	cp := pdfBox2Classpath(t)
	logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tpl := manager.Core("uebung")
	data := reporttemplate.DefaultsWithContext(tpl, map[string]any{})
	data["thema"], data["datum"] = "Externer PDFBox Vorlagentest", "2026-12-01"
	r := model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}, model.Data(data))
	cert, private := encryptionTestCertificate(t)
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "encrypted.pdf")
	if err = WriteTemplateEncrypted(pdfPath, r, tpl, logo, "Testfeuerwehr", func(string) string { return "" }, cert); err != nil {
		t.Fatal(err)
	}
	certPath, keyPath, p12Path := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem"), filepath.Join(dir, "reader.p12")
	if err = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("openssl", "pkcs12", "-export", "-inkey", keyPath, "-in", certPath, "-out", p12Path, "-name", "test", "-passout", "pass:")
	if output, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("openssl pkcs12: %v: %s", runErr, output)
	}
	source := `import java.io.*; import org.apache.pdfbox.pdmodel.PDDocument; import org.apache.pdfbox.text.PDFTextStripper; public class VerifyPDF { public static void main(String[] a) throws Exception { try (InputStream keys=new FileInputStream(a[1]); PDDocument doc=PDDocument.load(new File(a[0]), "", keys, "test")) { System.out.print(doc.getNumberOfPages()+"\n"+new PDFTextStripper().getText(doc)); } } }`
	sourcePath := filepath.Join(dir, "VerifyPDF.java")
	if err = os.WriteFile(sourcePath, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if output, runErr := exec.Command("javac", "-cp", cp, sourcePath).CombinedOutput(); runErr != nil {
		t.Fatalf("javac PDFBox verifier: %v: %s", runErr, output)
	}
	output, runErr := exec.Command("java", "-cp", dir+string(os.PathListSeparator)+cp, "VerifyPDF", pdfPath, p12Path).CombinedOutput()
	if runErr != nil {
		t.Fatalf("PDFBox decrypt/open: %v: %s", runErr, output)
	}
	if !bytes.Contains(output, []byte("Externer PDFBox Vorlagentest")) {
		t.Fatalf("PDFBox did not extract expected text: %s", output)
	}
}

func TestFitHeaderText(t *testing.T) {
	if got := headerWidth("W", 1000); got != 944 {
		t.Fatalf("Helvetica W width = %.0f, want 944", got)
	}
	if got := headerWidth("—", 1000); got != 1000 {
		t.Fatalf("Helvetica em dash width = %.0f, want 1000", got)
	}
	if got := headerWidth("ß", 1000); got != 611 {
		t.Fatalf("Helvetica germandbls width = %.0f, want 611", got)
	}
	text, size := fitHeaderText(strings.Repeat("Sehr lange Feuerwehrbezeichnung ", 40), right-left-58)
	if headerWidth(text, size) > right-left-58 || !strings.HasSuffix(text, "…") || size < 7 {
		t.Fatalf("header text does not fit: %q at %.1f", text, size)
	}
	wide, wideSize := fitHeaderText(strings.Repeat("W", 49)+" EINSATZBERICHT", right-left-58)
	if headerWidth(wide, wideSize) > right-left-58 || wideSize > 8 {
		t.Fatalf("wide Helvetica header does not fit: %q at %.1f", wide, wideSize)
	}
	veryWide, _ := fitHeaderText(strings.Repeat("W", 70)+" EINSATZBERICHT", right-left-58)
	if !strings.HasSuffix(veryWide, "…") {
		t.Fatalf("oversized Helvetica header must be truncated: %q", veryWide)
	}
}

func TestDuration(t *testing.T) {
	if duration("23:45", "00:15") != "0:30 h" {
		t.Fatal("cross midnight")
	}
}

func historicalPDFCore(t *testing.T, manager *reporttemplate.Manager, typ string) *reporttemplate.Template {
	t.Helper()
	// Legacy parity uses the original definition from a fresh registry, not
	// the latest core version used to create new reports.
	tpl := manager.ResolveVersion("de.ffw.core."+typ, "1.0.0")
	if tpl == nil || !tpl.Core {
		t.Fatalf("historical core PDF template %s@1.0.0 not found", typ)
	}
	return tpl
}

func TestHistoricalCoreTemplatePDFPageCountsAndSemanticContent(t *testing.T) {
	logoPath := "../../img/FFW-Einsatzbericht-Schild.png"
	logo, err := os.ReadFile(logoPath)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		typ   string
		pages int
		photo bool
		wants []string
	}{
		{"einsatz", 2, false, []string{"Einsatzbericht", "Allgemeine Einsatzdaten", "Stand"}},
		{"sicherheitswache", 4, true, []string{"Bericht der Sicherheitswache", "Checkliste Sicherheitswache", "Bei Nichterscheinen", "[X] offenes Feuer", "Bühne", "Stand"}},
		{"uebung", 1, false, []string{"bungsdokumentation", "UVV-Themen und Sicherheitshinweise"}},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			tpl := historicalPDFCore(t, manager, tc.typ)
			data := reporttemplate.DefaultsWithContext(tpl, map[string]any{})
			data["datum"], data["thema"], data["veranstaltung"] = "2026-12-01", "Atemschutz", "Theaterabend"
			switch tc.typ {
			case "einsatz":
				data["beteiligte"], data["anwesend"], data["anwesendZusatz"] = []any{"Max Muster"}, []any{"Anna Aktiv"}, []any{"Jan Zusatz"}
			case "sicherheitswache":
				data["posten"] = []any{map[string]any{"name": "Chris", "vermerk": "", "zusatz": true}}
				data["eingesetzt"].(map[string]any)["feuer"].(map[string]any)["aktiv"] = true
				data["eingesetzt"].(map[string]any)["feuer"].(map[string]any)["details"] = "Bühne"
				data["schutzvorhangGeprueft"], data["schutzvorhangHerabgelassen"] = "18:00", "18:30"
				data["vorkommnisse"].(map[string]any)["rettungswege"] = true
			case "uebung":
				data["leiter"] = []any{"Erika Leitung"}
			}
			r := model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}, model.Data(data))
			if tc.photo {
				r.Photos = []model.Photo{{ID: "11111111111111111111111111111111", File: "11111111111111111111111111111111.jpg", Caption: "Dokumentation"}}
			}
			path := filepath.Join(t.TempDir(), tc.typ+".pdf")
			if err := WriteTemplate(path, r, tpl, logo, "Testfeuerwehr", func(string) string { return logoPath }); err != nil {
				t.Fatal(err)
			}
			pdf, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(pdf, []byte("/Count "+strconv.Itoa(tc.pages))) {
				t.Fatalf("unexpected page count, wanted %d got page objects %d", tc.pages, bytes.Count(pdf, []byte("/Type /Page ")))
			}
			for _, want := range tc.wants {
				if !bytes.Contains(pdf, []byte(pdfText(want))) {
					t.Errorf("missing semantic content %q", want)
				}
			}
		})
	}
}

func TestSicherheitswacheCoreTemplateWithoutPhotosMatchesLegacyContent(t *testing.T) {
	logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tpl := historicalPDFCore(t, manager, "sicherheitswache")
	data := reporttemplate.DefaultsWithContext(tpl, map[string]any{})
	data["datum"], data["veranstaltung"] = "2026-12-01", "Theaterabend"
	ref := model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}
	r := model.NewTemplate(ref, model.Data(data))
	path := filepath.Join(t.TempDir(), "sicherheitswache.pdf")
	if err = WriteTemplate(path, r, tpl, logo, "Testfeuerwehr", func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(pdf, []byte("/Count 3")) {
		t.Fatalf("Sicherheitswache without photos must have 3 pages, got %d", bytes.Count(pdf, []byte("/Type /Page ")))
	}
	for _, option := range model.SW_EINGESETZT {
		if !bytes.Contains(pdf, []byte(pdfText("[ ] "+option.Label))) {
			t.Errorf("inactive eingesetzt row is not visibly unchecked: %q", option.Label)
		}
	}
	for _, instruction := range model.SW_SCHADENSEREIGNIS {
		prefix := []rune(instruction)
		if len(prefix) > 32 {
			prefix = prefix[:32]
		}
		if bytes.Contains(pdf, []byte(pdfText(instruction))) || bytes.Contains(pdf, []byte(pdfText(string(prefix)))) {
			t.Errorf("legacy-external incident instruction unexpectedly embedded: %q", instruction)
		}
	}
}

func TestCoreTemplateBlankPopulatedPhotoMatrixMatchesLegacyPageCounts(t *testing.T) {
	logoPath := "../../img/FFW-Einsatzbericht-Schild.png"
	logo, err := os.ReadFile(logoPath)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"einsatz", "sicherheitswache", "uebung"} {
		for _, populated := range []bool{false, true} {
			for _, photo := range []bool{false, true} {
				name := fmt.Sprintf("%s/populated=%t/photo=%t", typ, populated, photo)
				t.Run(name, func(t *testing.T) {
					tpl := historicalPDFCore(t, manager, typ)
					data := reporttemplate.DefaultsWithContext(tpl, map[string]any{})
					if populated {
						data["datum"], data["beginn"], data["ende"] = "2026-12-01", "18:00", "19:30"
						data["thema"], data["veranstaltung"], data["ort"] = "Atemschutz", "Theaterabend", "Musterstadt"
						data["einsatzart"], data["einsatzleiter"], data["wachhabender"] = "brand", "Max Muster", "Erika Wache"
						if typ == "einsatz" {
							data["beteiligte"], data["anwesend"], data["sonstigeBeteiligte"] = []any{"Max Muster"}, []any{"Anna Aktiv"}, "Firma Beispiel"
						}
						if typ == "uebung" {
							data["leiter"] = []any{"Erika Leitung"}
						}
					}
					legacy := model.New(typ, model.Defaults())
					legacy.Data = model.Data(data)
					generic := model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}, model.Data(data))
					if photo {
						p := model.Photo{ID: "11111111111111111111111111111111", File: "11111111111111111111111111111111.jpg", Caption: "Dokumentation"}
						legacy.Photos, generic.Photos = []model.Photo{p}, []model.Photo{p}
					}
					dir := t.TempDir()
					legacyPath, genericPath := filepath.Join(dir, "legacy.pdf"), filepath.Join(dir, "generic.pdf")
					photoPath := func(string) string { return logoPath }
					if err := Write(legacyPath, legacy, logo, "Testfeuerwehr", photoPath); err != nil {
						t.Fatal(err)
					}
					if err := WriteTemplate(genericPath, generic, tpl, logo, "Testfeuerwehr", photoPath); err != nil {
						t.Fatal(err)
					}
					legacyPDF, _ := os.ReadFile(legacyPath)
					genericPDF, _ := os.ReadFile(genericPath)
					legacyPages, genericPages := bytes.Count(legacyPDF, []byte("/Type /Page ")), bytes.Count(genericPDF, []byte("/Type /Page "))
					if legacyPages != genericPages {
						t.Fatalf("page count drift: legacy=%d generic=%d", legacyPages, genericPages)
					}
					if photo {
						legacyImages := photoTransforms.FindAllSubmatch(legacyPDF, -1)
						genericImages := photoTransforms.FindAllSubmatch(genericPDF, -1)
						if len(legacyImages) < 2 || len(genericImages) < 2 || !slices.EqualFunc(legacyImages[len(legacyImages)-1][1:], genericImages[len(genericImages)-1][1:], bytes.Equal) {
							t.Fatalf("historical photo placement drift: legacy=%q generic=%q", legacyImages, genericImages)
						}
					}
					for _, heading := range []string{"Andere Feuerwehren & sonstige Stellen", "Verhalten bei einem Schadensereignis"} {
						encoded := []byte(pdfText(heading))
						if bytes.Contains(legacyPDF, encoded) != bytes.Contains(genericPDF, encoded) {
							t.Fatalf("conditional section drift for %q", heading)
						}
					}
					var subtitle string
					switch typ {
					case "einsatz":
						subtitle = model.Date(model.Data(data).String("datum")) + " · " + model.Data(data).String("beginn") + " – " + model.Data(data).String("ende") + " · " + duration(model.Data(data).String("beginn"), model.Data(data).String("ende"))
					case "sicherheitswache":
						subtitle = model.Data(data).String("veranstaltung") + " · " + model.Date(model.Data(data).String("datum"))
					}
					if subtitle != "" && (!bytes.Contains(legacyPDF, []byte(pdfText(subtitle))) || !bytes.Contains(genericPDF, []byte(pdfText(subtitle)))) {
						t.Fatalf("header subtitle drift: %q", subtitle)
					}
					if subtitle != "" && bytes.Count(legacyPDF, []byte(pdfText(subtitle))) != bytes.Count(genericPDF, []byte(pdfText(subtitle))) {
						t.Fatalf("header subtitle repetition drift for %q: legacy=%d generic=%d", subtitle, bytes.Count(legacyPDF, []byte(pdfText(subtitle))), bytes.Count(genericPDF, []byte(pdfText(subtitle))))
					}
					if bytes.Contains(genericPDF, []byte("NaN")) || bytes.Contains(genericPDF, []byte(" Inf")) {
						t.Fatal("invalid/clipped PDF coordinates")
					}
				})
			}
		}
	}
}

func TestCoreTemplatePDFsMatchLegacyPageCountsAndKeyStructure(t *testing.T) {
	logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reporttemplate.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		typ   string
		pages int
		wants []string
	}{
		{"einsatz", 2, []string{"Einsatzart", "Wasserentnahme", "Interner Vermerk"}},
		{"sicherheitswache", 3, []string{"Veranstaltungsort", "offenes Feuer", "Weitere Hinweise"}},
		{"uebung", 1, []string{"Thema", "Uhrzeit Ende", "19:30 Uhr 1:30 h", "Übungsleiter"}},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			tpl := historicalPDFCore(t, manager, tc.typ)
			data := reporttemplate.DefaultsWithContext(tpl, map[string]any{"ersteller": "Erika Leitung", "standardOrt": "Musterstadt"})
			data["datum"], data["beginn"], data["ende"] = "2026-12-01", "18:00", "19:30"
			data["thema"], data["veranstaltung"] = "Atemschutz", "Theaterabend"
			if tc.typ == "einsatz" {
				data["einsatzart"], data["einsatzleiter"], data["ort"] = "brand", "Max Muster", "Musterstraße 1"
				data["anwesend"] = []any{"Anna Aktiv"}
			}
			legacy := model.New(tc.typ, model.Defaults())
			legacy.Data = model.Data(data)
			ref := model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}
			generic := model.NewTemplate(ref, model.Data(data))
			dir := t.TempDir()
			legacyPath, genericPath := filepath.Join(dir, "legacy.pdf"), filepath.Join(dir, "generic.pdf")
			if err := Write(legacyPath, legacy, logo, "Testfeuerwehr", func(string) string { return "" }); err != nil {
				t.Fatal(err)
			}
			if err := WriteTemplate(genericPath, generic, tpl, logo, "Testfeuerwehr", func(string) string { return "" }); err != nil {
				t.Fatal(err)
			}
			legacyPDF, legacyErr := os.ReadFile(legacyPath)
			genericPDF, genericErr := os.ReadFile(genericPath)
			if legacyErr != nil || genericErr != nil {
				t.Fatalf("read generated PDFs: legacy=%v generic=%v", legacyErr, genericErr)
			}
			for name, pdf := range map[string][]byte{"legacy": legacyPDF, "generic": genericPDF} {
				if !bytes.Contains(pdf, []byte("/Count "+strconv.Itoa(tc.pages))) {
					t.Errorf("%s page count: got %d, want %d", name, bytes.Count(pdf, []byte("/Type /Page ")), tc.pages)
				}
				for _, want := range tc.wants {
					if !bytes.Contains(pdf, []byte(pdfText(want))) {
						t.Errorf("%s PDF missing %q", name, want)
					}
				}
			}
			if tc.typ == "sicherheitswache" && bytes.Contains(genericPDF, []byte("Veranstaltung & Zeiten")) {
				t.Error("generic Sicherheitswache has extra Veranstaltung & Zeiten heading")
			}
		})
	}
}

func TestGenericTemplatePDFUsesMappingAndDeclarativeBlocks(t *testing.T) {
	logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		t.Fatal(err)
	}
	tpl := &reporttemplate.Template{
		ID: "org.example.neutral", Version: "1.0.0", Digest: "sha256:test", Name: "Neutral",
		PDF: reporttemplate.PDFSpec{Title: "Neutraler Bericht", SubtitlePath: "subject", Footer: "Fiktive Vorlage", Blocks: []reporttemplate.PDFBlock{
			{Type: "section", Title: "Daten"},
			{Type: "rows", Columns: 2, Items: []reporttemplate.PDFItem{{Label: "Betreff", Path: "subject"}, {Label: "Anzahl", Path: "count"}}},
			{Type: "paragraph", Path: "summary"},
			{Type: "checklist", Path: "checks"},
			{Type: "signatures", Items: []reporttemplate.PDFItem{{Label: "Freigabe", Path: "approval"}}},
			{Type: "pageBreak"},
			{Type: "photos"},
		}},
		Mapping: reporttemplate.Mapping{Computed: map[string]reporttemplate.Computed{"summary": {Op: "concat", Paths: []string{"subject", "count"}, Separator: " / "}}},
	}
	r := model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}, model.Data{"subject": "Probe", "count": float64(3), "checks": []any{"A", "B"}, "approval": model.Signature{Paths: []string{"M0 0 L10 10"}, Width: 100, Height: 50}})
	path := filepath.Join(t.TempDir(), "generic.pdf")
	if err = WriteTemplate(path, r, tpl, logo, "Testfeuerwehr", func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Neutraler Bericht", "Probe", "Probe / 3", "Fiktive Vorlage", "[X] A", "Freigabe"} {
		if !bytes.Contains(data, []byte(want)) {
			t.Fatalf("generic PDF missing %q", want)
		}
	}
}

func TestDeclarativeFidelityBlocks(t *testing.T) {
	logo, err := os.ReadFile("../../img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		t.Fatal(err)
	}
	tpl := &reporttemplate.Template{ID: "org.example.fidelity", Version: "1", Digest: "sha256:test", Name: "Fidelity", PDF: reporttemplate.PDFSpec{Title: "Fidelity", Blocks: []reporttemplate.PDFBlock{
		{Type: "itemTable", Header: []string{"Gerät", "Anzahl", "Zeit"}, Items: []reporttemplate.PDFItem{{Label: "Pumpe", Paths: []string{"pump.count", "pump.time"}}, {Label: "Leer", Paths: []string{"empty.count", "empty.time"}}}},
		{Type: "numberedList", Path: "people", Label: "Beteiligter"},
		{Type: "listSummary", Title: "Anwesenheit ({count} Personen)", Items: []reporttemplate.PDFItem{{Path: "active"}, {Path: "additional"}}},
		{Type: "repeater", Path: "posts", Numbered: true, FlagPath: "extra", FlagSuffix: " (Z)", Fields: []reporttemplate.PDFItem{{Path: "name"}}},
		{Type: "rows", Items: []reporttemplate.PDFItem{{Label: "Vorhang", Paths: []string{"checked", "lowered"}, Format: "curtain"}}},
		{Type: "rows", Items: []reporttemplate.PDFItem{{Label: "offenes Feuer", Paths: []string{"used.active", "used.details"}, Format: "checkedDetail"}, {Label: "Uhrzeit Ende", Paths: []string{"begin", "end"}, Format: "endDuration"}}},
		{Type: "checkboxSummary", Items: []reporttemplate.PDFItem{{Label: "Rettungsweg", Path: "occurrence"}}},
	}}}
	data := model.Data{"pump": map[string]any{"count": 2, "time": "00:15"}, "people": []any{"Erika"}, "active": []any{"Anna"}, "additional": []any{"Ben"}, "posts": []any{map[string]any{"name": "Chris", "extra": true}}, "checked": "18:00", "lowered": "18:30", "used": map[string]any{"active": false, "details": "must stay hidden"}, "begin": "18:00", "end": "19:30", "occurrence": true}
	r := model.NewTemplate(model.TemplateRef{ID: tpl.ID, Version: tpl.Version, Digest: tpl.Digest, Name: tpl.Name}, data)
	path := filepath.Join(t.TempDir(), "fidelity.pdf")
	if err := WriteTemplate(path, r, tpl, logo, "Testfeuerwehr", func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Pumpe", "Beteiligter 1", "Erika", "Anwesenheit", "2 Personen", "Chris", "Z", "herabgelassen", "[ ] offenes Feuer", "19:30 Uhr 1:30 h", "[X] Rettungsweg"} {
		if !bytes.Contains(pdf, []byte(pdfText(want))) {
			t.Errorf("missing semantic content %q", want)
		}
	}
	if bytes.Contains(pdf, []byte("Leer")) {
		t.Error("unused item-table row rendered")
	}
	if bytes.Contains(pdf, []byte("must stay hidden")) {
		t.Error("inactive checked-detail value rendered")
	}
}
