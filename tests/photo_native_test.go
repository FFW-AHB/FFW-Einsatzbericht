package tests

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativePhotoBridgePreservesSourceOrientation(t *testing.T) {
	android, err := os.ReadFile("native/android/src/de/feuerwehr/einsatzbericht/bridge/BridgeActivity.java")
	if err != nil {
		t.Fatal(err)
	}
	// Bounded originals go to Go untouched; oversized originals keep EXIF next to the sample.
	source := string(android)
	copyAt := strings.Index(source, "copyGalleryPhoto(data.getData())")
	if copyAt < 0 || !strings.Contains(source, "0xff && (header[1] & 0xff) == 0xd8") ||
		!strings.Contains(source, "goFormat && GalleryPhotoSizing.fitsGo(") ||
		!strings.Contains(source, "goFormat || Build.VERSION.SDK_INT < 28") ||
		!strings.Contains(source, "file.renameTo(galleryOriginal())") {
		t.Fatal("Android gallery must preserve EXIF for both original and sampled photos")
	}
	ios, err := os.ReadFile("internal/platform/native_ios.m")
	if err != nil {
		t.Fatal(err)
	}
	draw, encode := strings.Index(string(ios), "[im drawInRect:"), strings.Index(string(ios), "UIImageJPEGRepresentation(")
	if draw < 0 || encode < draw {
		t.Fatal("iOS must draw the UIImage with imageOrientation before JPEG encoding")
	}
}

func TestAndroidGallerySamplingBounds(t *testing.T) {
	for _, command := range []string{"javac", "java"} {
		if _, err := exec.LookPath(command); err != nil {
			t.Skipf("%s unavailable", command)
		}
	}
	dir := t.TempDir()
	large := filepath.Join(dir, "64MP.jpg")
	// Encode a real 64 MP source without allocating a source-sized raster.
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, uniformGalleryPhoto{image.NewUniform(color.White), image.Rect(0, 0, 8000, 8000)}, nil); err != nil {
		t.Fatal(err)
	}
	const exifHeader = "\xff\xd8\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	if err := os.WriteFile(large, append([]byte(exifHeader), encoded.Bytes()[2:]...), 0600); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(dir, "GalleryPhotoProbe.java")
	if err := os.WriteFile(probe, []byte(`
package de.feuerwehr.einsatzbericht.bridge;
public final class GalleryPhotoProbe {
    public static void main(String[] args) throws Exception {
        check(8000, 8000, false, 8);  // 64 MP, even when compressed below 32 MiB
        byte[] large = java.nio.file.Files.readAllBytes(java.nio.file.Paths.get(args[0]));
        if (large.length > (32L << 20) || !canSample(large)) {
            throw new AssertionError("64 MP sequential JPEG with EXIF must remain eligible for sampling");
        }
        check(10000, 5000, true, 8);  // exactly 50 MP
        check(10000, 5001, false, 8);
        check(16000, 1, true, 16);
        check(16001, 1, false, 16);
        check(3200, 1000, true, 2);
        check(3201, 1000, true, 4);   // ceil, not truncation, bounds the raster
        check(Integer.MAX_VALUE, Integer.MAX_VALUE, false, 2097152);
        byte[] baseline = jpeg(false);
        expectJPEG(true, baseline, "single-scan sequential JPEG");
        int frame = marker(baseline, 0xc0);
        int scan = marker(baseline, 0xda);
        int end = baseline.length - 2;
        byte[] extendedSequential = baseline.clone();
        extendedSequential[frame + 1] = (byte) 0xc1;
        expectJPEG(true, extendedSequential, "8-bit extended sequential JPEG");
        byte[] comment = {(byte) 0xff, (byte) 0xfe, 0, 6, (byte) 0xff, (byte) 0xda, (byte) 0xff, (byte) 0xd9};
        expectJPEG(true, splice(baseline, 2, comment, 2), "marker-like bytes inside opaque metadata");
        expectJPEG(false, jpeg(true), "progressive JPEG");
        byte[] nonInterleaved = splice(baseline, scan + 7, new byte[0], scan + 11);
        nonInterleaved[scan + 3] = 8; // Scan header selects only the first of three components.
        nonInterleaved[scan + 4] = 1;
        expectJPEG(false, nonInterleaved, "partial sequential scan");
        expectJPEG(false, splice(baseline, end, new byte[] {(byte) 0xff, (byte) 0xda}, end),
            "extra scan marker after first scan");
        expectJPEG(false, java.util.Arrays.copyOf(baseline, end + 1), "truncated EOI");
        byte[] badLength = baseline.clone();
        badLength[frame + 3] = 1;
        expectJPEG(false, badLength, "invalid segment length");
        byte[] duplicateComponent = baseline.clone();
        duplicateComponent[scan + 7] = duplicateComponent[scan + 5];
        expectJPEG(false, duplicateComponent, "duplicate scan component");
        byte[] spectralSelection = baseline.clone();
        spectralSelection[scan + 12] = 62;
        expectJPEG(false, spectralSelection, "non-sequential scan parameters");
        byte[] png = new byte[29];
        png[0] = (byte) 0x89;
        png[12] = 'I'; png[13] = 'H'; png[14] = 'D'; png[15] = 'R';
        if (!canSample(png)) throw new AssertionError("streamable PNG");
        png[28] = 1;
        if (canSample(png)) throw new AssertionError("Adam7 needs full scratch raster");
        byte[] webp = "RIFF\026\000\000\000WEBPVP8 \012\000\000\000          ".getBytes(java.nio.charset.StandardCharsets.US_ASCII);
        if (!canSample(webp)) throw new AssertionError("streamable opaque VP8");
        webp[15] = 'L';
        if (canSample(webp)) throw new AssertionError("VP8L needs full scratch raster");
        byte[] extended = ("RIFF\060\000\000\000WEBPVP8X\012\000\000\000\010\000\000\000\002\000\000\001\000\000" +
            "VP8 \012\000\000\000          EXIF\000\000\000\000").getBytes(java.nio.charset.StandardCharsets.US_ASCII);
        if (!canSample(extended)) throw new AssertionError("streamable opaque VP8 with EXIF");
        extended[20] |= 16;
        if (canSample(extended)) throw new AssertionError("extended VP8 alpha needs full scratch raster");
    }
    private static void expectJPEG(boolean expected, byte[] jpeg, String description) throws Exception {
        if (canSample(jpeg) != expected) throw new AssertionError(description);
    }
    private static byte[] jpeg(boolean progressive) throws Exception {
        java.awt.image.BufferedImage image = new java.awt.image.BufferedImage(48, 32, java.awt.image.BufferedImage.TYPE_INT_RGB);
        for (int y = 0; y < image.getHeight(); y++) {
            for (int x = 0; x < image.getWidth(); x++) image.setRGB(x, y, (x * 5 << 16) | (y * 7 << 8));
        }
        javax.imageio.ImageWriter writer = javax.imageio.ImageIO.getImageWritersByFormatName("jpeg").next();
        java.io.ByteArrayOutputStream data = new java.io.ByteArrayOutputStream();
        try (javax.imageio.stream.ImageOutputStream out = new javax.imageio.stream.MemoryCacheImageOutputStream(data)) {
            writer.setOutput(out);
            javax.imageio.ImageWriteParam options = writer.getDefaultWriteParam();
            options.setProgressiveMode(progressive ? javax.imageio.ImageWriteParam.MODE_DEFAULT : javax.imageio.ImageWriteParam.MODE_DISABLED);
            writer.write(null, new javax.imageio.IIOImage(image, null, null), options);
        } finally {
            writer.dispose();
        }
        return data.toByteArray();
    }
    private static int marker(byte[] jpeg, int target) {
        for (int i = 2; i + 3 < jpeg.length;) {
            if ((jpeg[i] & 255) != 255) throw new AssertionError("invalid fixture marker");
            if ((jpeg[i + 1] & 255) == target) return i;
            i += 2 + ((jpeg[i + 2] & 255) << 8) + (jpeg[i + 3] & 255);
        }
        throw new AssertionError("fixture marker not found: " + target);
    }
    private static byte[] splice(byte[] jpeg, int start, byte[] insert, int end) {
        byte[] result = new byte[start + insert.length + jpeg.length - end];
        System.arraycopy(jpeg, 0, result, 0, start);
        System.arraycopy(insert, 0, result, start, insert.length);
        System.arraycopy(jpeg, end, result, start + insert.length, jpeg.length - end);
        return result;
    }
    private static boolean canSample(byte[] metadata) throws Exception {
        java.nio.file.Path file = java.nio.file.Files.createTempFile("gallery-probe", ".image");
        try {
            java.nio.file.Files.write(file, metadata);
            return GalleryPhotoSizing.canSampleOversized(metadata, file.toFile());
        } finally {
            java.nio.file.Files.delete(file);
        }
    }
    private static void check(int w, int h, boolean passThrough, int sample) {
        if (GalleryPhotoSizing.fitsGo(w, h) != passThrough || GalleryPhotoSizing.sample(w, h) != sample) {
            throw new AssertionError(w + "x" + h + " gallery sizing");
        }
    }
}`), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("javac", "--release", "8", "-d", dir,
		"native/android/src/de/feuerwehr/einsatzbericht/bridge/GalleryPhotoSizing.java", probe).CombinedOutput(); err != nil {
		t.Fatalf("compile Android sizing probe: %v\n%s", err, out)
	}
	if out, err := exec.Command("java", "-Djava.io.tmpdir="+dir, "-cp", dir, "de.feuerwehr.einsatzbericht.bridge.GalleryPhotoProbe", large).CombinedOutput(); err != nil {
		t.Fatalf("Android sizing probe: %v\n%s", err, out)
	}
}

type uniformGalleryPhoto struct {
	*image.Uniform
	bounds image.Rectangle
}

func (im uniformGalleryPhoto) Bounds() image.Rectangle { return im.bounds }
