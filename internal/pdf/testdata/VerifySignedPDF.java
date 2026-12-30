import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Files;
import java.security.Security;
import java.util.Arrays;
import java.util.List;
import org.apache.pdfbox.pdmodel.PDDocument;
import org.apache.pdfbox.pdmodel.interactive.digitalsignature.PDSignature;
import org.apache.pdfbox.pdmodel.interactive.form.PDSignatureField;
import org.apache.pdfbox.text.PDFTextStripper;
import org.bouncycastle.cert.X509CertificateHolder;
import org.bouncycastle.cms.CMSProcessableByteArray;
import org.bouncycastle.cms.CMSSignedData;
import org.bouncycastle.cms.SignerInformation;
import org.bouncycastle.cms.jcajce.JcaSimpleSignerInfoVerifierBuilder;
import org.bouncycastle.jce.provider.BouncyCastleProvider;

public class VerifySignedPDF {
    private static void require(boolean condition, String message) {
        if (!condition) {
            throw new AssertionError(message);
        }
    }

    private static PDDocument open(File pdf, String keyPath) throws IOException {
        if (keyPath.isEmpty()) {
            return PDDocument.load(pdf);
        }
        try (PDDocument unused = PDDocument.load(pdf)) {
            throw new AssertionError("opened public-key encrypted PDF without recipient credentials");
        } catch (IOException expected) {
            System.out.println("PDFBox did not open the PDF without recipient credentials");
        }
        try (InputStream keys = Files.newInputStream(new File(keyPath).toPath())) {
            return PDDocument.load(pdf, "", keys, "test");
        }
    }

    private static void requireText(String expected, String actual, String field) {
        require(expected.isEmpty() ? actual == null : expected.equals(actual),
                "incorrect signature " + field + ": expected '" + expected + "', got '" + actual + "'");
    }

    public static void main(String[] args) throws Exception {
        Security.addProvider(new BouncyCastleProvider());
        File pdf = new File(args[0]);
        byte[] raw = Files.readAllBytes(pdf.toPath());
        try (PDDocument doc = open(pdf, args[1])) {
            require(doc.isEncrypted() == !args[1].isEmpty(), "PDFBox detected unexpected encryption status");
            require(new PDFTextStripper().getText(doc).contains(args[2]), "PDFBox failed to recover expected report text");
            List<PDSignatureField> fields = doc.getSignatureFields();
            require(fields.size() == 1, "missing signature field");
            require("Signature1".equals(fields.get(0).getFullyQualifiedName()), "field name not decrypted");
            PDSignature signature = fields.get(0).getSignature();
            require("ETSI.CAdES.detached".equals(signature.getSubFilter()), "wrong PDF signature subfilter");
            require(signature.getSignDate() != null, "signature date not decrypted");
            requireText(args[3], signature.getName(), "Name");
            requireText(args[4], signature.getContactInfo(), "ContactInfo");
            requireText(args[5], signature.getReason(), "Reason");
            requireText(args[6], signature.getLocation(), "Location");
            byte[] contents = signature.getContents(raw);
            require(Arrays.equals(contents, signature.getContents()), "signature dictionary changed Contents");
            int[] range = signature.getByteRange();
            require(range.length == 4 && range[0] == 0 && (long) range[2] + range[3] == raw.length,
                    "signature does not cover the full PDF");
            CMSProcessableByteArray signedBytes = new CMSProcessableByteArray(signature.getSignedContent(raw));
            CMSSignedData cms = new CMSSignedData(signedBytes, contents);
            require(cms.getSignerInfos().size() == 1, "unexpected CMS signer count");
            SignerInformation signer = cms.getSignerInfos().getSigners().iterator().next();
            X509CertificateHolder cert = (X509CertificateHolder) cms.getCertificates().getMatches(signer.getSID()).iterator().next();
            require(signer.verify(new JcaSimpleSignerInfoVerifierBuilder().setProvider("BC").build(cert)), "CMS signature invalid");
            System.out.println("PDFBox verified report text and signature metadata; Bouncy Castle verified the CMS over the original bytes");
        }
    }
}
