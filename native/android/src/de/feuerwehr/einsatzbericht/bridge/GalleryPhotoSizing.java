package de.feuerwehr.einsatzbericht.bridge;

import java.io.BufferedInputStream;
import java.io.DataInputStream;
import java.io.EOFException;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.RandomAccessFile;

final class GalleryPhotoSizing {
    static final int OUTPUT_EDGE = 1600;

    private GalleryPhotoSizing() {}

    // Keep these original-raster limits in sync with Go's photoimage package.
    static boolean fitsGo(int width, int height) {
        return width > 0 && height > 0 && width <= 16000 && height <= 16000 &&
                (long) width * height <= 50_000_000;
    }

    static int sample(int width, int height) {
        int longest = Math.max(width, height);
        int sample = 1;
        // BitmapFactory rounds down non-powers of two. Allow for codec rounding up
        // the resulting dimensions, and avoid overflow when calculating the ceil.
        while ((longest + (long) sample - 1) / sample > OUTPUT_EDGE) sample <<= 1;
        return sample;
    }

    // Called only for a recognized JPEG, PNG or WebP. On older Android, sampled
    // decoding can still need source-sized workspace for some coding modes.
    static boolean canSampleOversized(byte[] header, File source) throws IOException {
        if ((header[0] & 0xff) == 0xff) return isSingleScanJPEG(source);
        long length = source.length();
        if ((header[0] & 0xff) == 0x89) {
            return length >= 29 && header[12] == 'I' && header[13] == 'H' &&
                    header[14] == 'D' && header[15] == 'R' && header[28] == 0;
        }
        // Only a single, opaque VP8 frame can use native row-wise scaling.
        // Accept extended metadata, but never VP8L, ALPH or animation chunks.
        try (RandomAccessFile in = new RandomAccessFile(source, "r")) {
            if (length < 30 || in.readInt() != 0x52494646 || // RIFF
                    (Integer.reverseBytes(in.readInt()) & 0xffff_ffffL) + 8 != length ||
                    in.readInt() != 0x57454250) return false; // WEBP
            boolean extended = false, frame = false;
            long position = 12;
            while (length - position >= 8) {
                in.seek(position);
                int kind = in.readInt();
                long size = Integer.reverseBytes(in.readInt()) & 0xffff_ffffL;
                long next = position + 8 + size + (size & 1);
                if (next > length) return false;
                switch (kind) {
                    case 0x56503858: // VP8X
                        if (position != 12 || size != 10 || (in.readUnsignedByte() & 0x12) != 0) return false;
                        extended = true;
                        break;
                    case 0x56503820: // VP8
                        if (frame || size < 10 || (!extended && next != length)) return false;
                        frame = true;
                        break;
                    case 0x49434350: // ICCP
                    case 0x45584946: // EXIF
                    case 0x584d5020: // XMP
                        if (!extended) return false;
                        break;
                    default:
                        return false;
                }
                position = next;
            }
            return frame && position == length;
        }
    }

    // Android 8.1's JPEG decoder can allocate full-image coefficient buffers for
    // progressive or multi-scan input even when the requested bitmap is sampled.
    // Verify the scan structure, not the entropy payload, of the size-capped copy.
    private static boolean isSingleScanJPEG(File source) throws IOException {
        try (DataInputStream in = new DataInputStream(new BufferedInputStream(new FileInputStream(source)))) {
            if (in.readUnsignedShort() != 0xffd8) return false; // SOI
            boolean[] frameComponents = new boolean[256];
            int componentCount = 0;
            while (in.readUnsignedByte() == 0xff) {
                int marker = jpegMarker(in);
                int length = in.readUnsignedShort();
                if (length < 2) return false;
                switch (marker) {
                    case 0xc0: // SOF0: baseline DCT
                    case 0xc1: // SOF1: extended sequential DCT
                        if (componentCount != 0 || length < 11 || in.readUnsignedByte() != 8 ||
                                in.readUnsignedShort() == 0 || in.readUnsignedShort() == 0) return false;
                        componentCount = in.readUnsignedByte();
                        if ((componentCount != 1 && componentCount != 3 && componentCount != 4) ||
                                length != 8 + 3 * componentCount) return false;
                        for (int i = 0; i < componentCount; i++) {
                            int id = in.readUnsignedByte();
                            int sampling = in.readUnsignedByte();
                            int horizontal = sampling >>> 4, vertical = sampling & 0x0f;
                            if (frameComponents[id] || horizontal < 1 || horizontal > 4 ||
                                    vertical < 1 || vertical > 4 || in.readUnsignedByte() > 3) return false;
                            frameComponents[id] = true;
                        }
                        break;
                    case 0xda: // SOS: one full sequential scan must cover every component.
                        if (componentCount == 0 || length != 6 + 2 * componentCount ||
                                in.readUnsignedByte() != componentCount) return false;
                        for (int i = 0; i < componentCount; i++) {
                            int id = in.readUnsignedByte();
                            int tables = in.readUnsignedByte();
                            if (!frameComponents[id] || (tables >>> 4) > 3 || (tables & 0x0f) > 3) return false;
                            frameComponents[id] = false;
                        }
                        return in.readUnsignedByte() == 0 && in.readUnsignedByte() == 63 &&
                                in.readUnsignedByte() == 0 && endsAfterJPEGScan(in);
                    case 0xdd: // DRI
                    case 0xc4: // DHT
                    case 0xdb: // DQT
                    case 0xfe: // COM
                        if ((marker == 0xdd && length != 4) || in.skipBytes(length - 2) != length - 2) return false;
                        break;
                    default:
                        // Only APPn segments (including EXIF) are opaque. Reject
                        // progressive and other frame types, extensions and unknown markers.
                        if (marker < 0xe0 || marker > 0xef || in.skipBytes(length - 2) != length - 2) return false;
                }
            }
            return false;
        } catch (EOFException e) {
            return false; // Incomplete marker, segment, scan header or scan.
        }
    }

    private static int jpegMarker(DataInputStream in) throws IOException {
        int marker;
        do { marker = in.readUnsignedByte(); } while (marker == 0xff); // marker fill bytes
        return marker;
    }

    private static boolean endsAfterJPEGScan(DataInputStream in) throws IOException {
        boolean hasEntropy = false;
        while (true) {
            if (in.readUnsignedByte() != 0xff) {
                hasEntropy = true;
                continue;
            }
            int marker = jpegMarker(in);
            if (marker == 0) { // Byte-stuffed entropy data (FF 00).
                hasEntropy = true;
            } else if (marker < 0xd0 || marker > 0xd7) { // RST0–RST7 stay within the scan.
                return marker == 0xd9 && hasEntropy && in.read() == -1; // EOI, no additional scans or data.
            }
        }
    }
}
