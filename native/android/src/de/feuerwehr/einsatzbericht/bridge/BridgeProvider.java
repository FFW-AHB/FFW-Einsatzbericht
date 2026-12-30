package de.feuerwehr.einsatzbericht.bridge;
import android.content.*;
import android.database.*;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import java.io.*;
public final class BridgeProvider extends ContentProvider {
    public boolean onCreate(){return true;}
    static boolean isExport(String name) {
        return name.matches("[a-f0-9]{32}_[^/\\\\]+\\.(pdf|pem|p12)");
    }
    static String mimeType(String name) {
        if (name.endsWith(".jpg")) return "image/jpeg";
        if (name.endsWith(".pem")) return "application/x-pem-file";
        if (name.endsWith(".p12")) return "application/x-pkcs12";
        return "application/pdf";
    }
    private File file(Uri uri) {
        String name = uri.getLastPathSegment();
        if (name == null || !(name.matches("[a-f0-9]{32}\\.jpg") || isExport(name))) {
            throw new SecurityException("Ungültiger Dateiname");
        }
        return new File(new File(getContext().getFilesDir(), "ffw-bridge"), name);
    }
    public String getType(Uri uri) { return mimeType(file(uri).getName()); }
    public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        File file = file(uri);
        if (!"r".equals(mode) && !file.getName().endsWith(".jpg")) throw new SecurityException("Exportdatei schreibgeschützt");
        return ParcelFileDescriptor.open(file, mode.contains("w") ? ParcelFileDescriptor.MODE_READ_WRITE | ParcelFileDescriptor.MODE_CREATE | ParcelFileDescriptor.MODE_TRUNCATE : ParcelFileDescriptor.MODE_READ_ONLY);
    }
    public Cursor query(Uri uri, String[] projection, String selection, String[] args, String sort) {
        File file = file(uri);
        String[] columns = projection == null ? new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE} : projection;
        MatrixCursor cursor = new MatrixCursor(columns);
        Object[] row = new Object[columns.length];
        for (int i = 0; i < columns.length; i++) {
            if (columns[i].equals(OpenableColumns.DISPLAY_NAME)) row[i] = isExport(file.getName()) ? file.getName().substring(33) : "Foto.jpg";
            else if (columns[i].equals(OpenableColumns.SIZE)) row[i] = file.length();
        }
        cursor.addRow(row);
        return cursor;
    }
    public Uri insert(Uri u,ContentValues v){throw new UnsupportedOperationException();}public int delete(Uri u,String s,String[] a){throw new UnsupportedOperationException();}public int update(Uri u,ContentValues v,String s,String[] a){throw new UnsupportedOperationException();}
}
