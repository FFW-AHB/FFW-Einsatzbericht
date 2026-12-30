package de.feuerwehr.einsatzbericht.bridge;

import android.Manifest;
import android.app.Activity;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.ImageDecoder;
import android.location.*;
import android.net.Uri;
import android.os.*;
import android.print.*;
import android.provider.MediaStore;
import android.view.Gravity;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.TextView;
import android.window.OnBackInvokedCallback;
import android.window.OnBackInvokedDispatcher;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.Locale;

public final class BridgeActivity extends Activity {
    private static final long MAX_PHOTO_BYTES = 32L << 20; // Same cap as Go photoimage.MaxBytes.
    private static final int LOCATION_PERMISSION_REQUEST = 3;
    private static final String LOCATION_PERMISSION_PENDING = "locationPermissionPending";
    private static final String LOCATION_SESSION_DEADLINE = "locationSessionDeadline";
    private static final long LOCATION_TIMEOUT_MS = 30_000;
    // The full permission/lookup session must finish before Go's 5-minute bridge watchdog.
    private static final long LOCATION_SESSION_TIMEOUT_MS = 4 * 60_000L;
    private String token, action;
    private File dir;
    private final Handler locationHandler = new Handler(Looper.getMainLooper());
    private final Runnable locationTimeout = () -> result("error:Standortabfrage: Zeitüberschreitung");
    private LocationManager location;
    private LocationListener listener;
    private long locationDeadline;
    private boolean locationPermissionPending, locationResumed;
    private Runnable unregisterLocationBack;
    private boolean finished;
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        token=getIntent().getStringExtra("token");action=getIntent().getStringExtra("action");
        dir=new File(getFilesDir(),"ffw-bridge");dir.mkdirs();
        if(token==null || !token.matches("[a-f0-9]{32}")){token=null;finish();return;}
        if(state!=null && ("camera".equals(action)||"gallery".equals(action)))return;
        try {
            switch(action){
                case "camera": camera();break;
                case "gallery": Intent pick=new Intent(Intent.ACTION_OPEN_DOCUMENT);pick.setType("image/*");pick.addCategory(Intent.CATEGORY_OPENABLE);startActivityForResult(pick,2);break;
                case "location":
                    showLocationProgress();
                    locationPermissionPending = state != null && state.getBoolean(LOCATION_PERMISSION_PENDING);
                    long now = SystemClock.elapsedRealtime();
                    locationDeadline = state == null ? now + LOCATION_SESSION_TIMEOUT_MS
                            : state.getLong(LOCATION_SESSION_DEADLINE, now + LOCATION_SESSION_TIMEOUT_MS);
                    locationHandler.postDelayed(locationTimeout, Math.max(0L, locationDeadline - now));
                    if (Build.VERSION.SDK_INT >= 33) unregisterLocationBack = Api33.registerBackCallback(this);
                    break;
                case "share": share();break;
                case "print": print();break;
                default: result("error:Unbekannte Aktion");
            }
        } catch(Exception e){result("error:"+e.getMessage());}
    }
    private Uri uri(String name){return Uri.parse("content://"+getPackageName()+".bridge/"+Uri.encode(name));}
    private File photograph(){return new File(dir,token+".jpg");}
    private File galleryOriginal(){return new File(dir,token+".source");}
    private void camera(){
        Intent i=new Intent(MediaStore.ACTION_IMAGE_CAPTURE);Uri output=uri(token+".jpg");
        i.putExtra(MediaStore.EXTRA_OUTPUT,output);i.setClipData(ClipData.newRawUri("Foto",output));i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION|Intent.FLAG_GRANT_WRITE_URI_PERMISSION);
        startActivityForResult(i,1);
    }
    @Override protected void onActivityResult(int request,int code,Intent data){
        super.onActivityResult(request,code,data);
        if(code!=RESULT_OK){photograph().delete();result("cancel");return;}
        try{
            boolean sampled = false;
            if(request==2){
                if (data == null || data.getData() == null) throw new IOException("Keine Fotodatei vorhanden");
                sampled = copyGalleryPhoto(data.getData());
            }
            if(!photograph().isFile()||photograph().length()==0)throw new IOException("Keine Fotodatei vorhanden");
            result(sampled ? "photo-sampled" : "photo");
        }catch(Exception e){photograph().delete();if(request==2)galleryOriginal().delete();result("error:"+e.getMessage());}
    }
    private boolean copyGalleryPhoto(Uri source) throws IOException {
        File file = photograph();
        byte[] header = new byte[29];
        try (InputStream sourceStream = getContentResolver().openInputStream(source)) {
            if (sourceStream == null) throw new IOException("Keine Fotodatei vorhanden");
            try (BufferedInputStream in = new BufferedInputStream(sourceStream);
                 OutputStream out = new FileOutputStream(file)) {
                int head = 0;
                byte[] buffer = new byte[16 * 1024];
                long total = 0;
                for (int n; (n = in.read(buffer)) != -1;) {
                    total += n;
                    if (total > MAX_PHOTO_BYTES) throw new IOException("Foto ist zu groß");
                    if (head < header.length) {
                        int copy = Math.min(header.length - head, n);
                        System.arraycopy(buffer, 0, header, head, copy);
                        head += copy;
                    }
                    out.write(buffer, 0, n);
                }
            }
        }
        boolean goFormat = goPhotoFormat(header);
        Bitmap img;
        if (goFormat || Build.VERSION.SDK_INT < 28) {
            BitmapFactory.Options options = new BitmapFactory.Options();
            options.inJustDecodeBounds = true;
            BitmapFactory.decodeFile(file.getPath(), options);
            if (options.outWidth <= 0 || options.outHeight <= 0) throw new IOException("Bildformat nicht unterstützt");
            // Keep bounded originals unchanged. Sample larger ones before decoding
            // even on API 23–27; the original then supplies orientation to Go.
            if (goFormat && GalleryPhotoSizing.fitsGo(options.outWidth, options.outHeight)) return false;
            if (goFormat && !GalleryPhotoSizing.canSampleOversized(header, file)) {
                throw new IOException("Dieses Fotoformat ist für die Bildgröße nicht geeignet");
            }
            options.inSampleSize = GalleryPhotoSizing.sample(options.outWidth, options.outHeight);
            options.inJustDecodeBounds = false;
            img = BitmapFactory.decodeFile(file.getPath(), options);
        } else {
            // ImageDecoder bakes orientation into formats such as HEIF before JPEG conversion.
            img = PhotoApi28.decode(file);
        }
        if (img == null) throw new IOException("Bildformat nicht unterstützt");
        try {
            if (Math.max(img.getWidth(), img.getHeight()) > GalleryPhotoSizing.OUTPUT_EDGE) throw new IOException("Foto ist zu groß");
            if (goFormat && !file.renameTo(galleryOriginal())) throw new IOException("Originalfoto konnte nicht gesichert werden");
            try (OutputStream out = new FileOutputStream(file)) {
                if (!img.compress(Bitmap.CompressFormat.JPEG, 85, out)) throw new IOException("JPEG-Konvertierung fehlgeschlagen");
            }
        } finally {
            img.recycle();
        }
        return goFormat;
    }
    private static boolean goPhotoFormat(byte[] header) {
        return ((header[0] & 0xff) == 0xff && (header[1] & 0xff) == 0xd8) ||
                ((header[0] & 0xff) == 0x89 && "PNG\r\n\u001a\n".equals(new String(header, 1, 7, StandardCharsets.US_ASCII))) ||
                ("RIFF".equals(new String(header, 0, 4, StandardCharsets.US_ASCII)) &&
                        "WEBP".equals(new String(header, 8, 4, StandardCharsets.US_ASCII)));
    }
    private static final class PhotoApi28 {
        static Bitmap decode(File file) throws IOException {
            return ImageDecoder.decodeBitmap(ImageDecoder.createSource(file), (decoder, info, source) -> {
                int w = info.getSize().getWidth(), h = info.getSize().getHeight();
                if (Math.max(w, h) > GalleryPhotoSizing.OUTPUT_EDGE) {
                    double ratio = (double) GalleryPhotoSizing.OUTPUT_EDGE / Math.max(w, h);
                    decoder.setTargetSize(Math.max(1, (int) (w * ratio)), Math.max(1, (int) (h * ratio)));
                }
                decoder.setAllocator(ImageDecoder.ALLOCATOR_SOFTWARE);
            });
        }
    }
    private void showLocationProgress() {
        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setGravity(Gravity.CENTER);
        int spacing = Math.round(16 * getResources().getDisplayMetrics().density);
        content.setPadding(spacing, spacing, spacing, spacing);

        ProgressBar spinner = new ProgressBar(this);
        spinner.setIndeterminate(true);
        content.addView(spinner, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT));

        TextView message = new TextView(this);
        message.setText("Standort wird ermittelt …");
        message.setTextSize(18);
        message.setGravity(Gravity.CENTER);
        message.setPadding(0, spacing, 0, spacing);
        content.addView(message);

        Button cancel = new Button(this);
        cancel.setText("Abbrechen");
        cancel.setOnClickListener(v -> cancelLocation());
        content.addView(cancel, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT));
        setContentView(content);
    }

    private boolean isLocationAction() {
        return "location".equals(action) && token != null;
    }

    @Override protected void onResume() {
        super.onResume();
        if (!isLocationAction() || finished || isFinishing()) return;
        if (SystemClock.elapsedRealtime() >= locationDeadline) {
            locationTimeout.run();
            return;
        }
        locationResumed = true;
        if (!locationPermissionPending && listener == null) locate();
    }

    @Override protected void onPause() {
        locationResumed = false;
        super.onPause();
    }

    @Override protected void onStop() {
        super.onStop();
        // Android can cover the Activity with its permission UI while a request is pending.
        if (isLocationAction() && !isFinishing() && !locationPermissionPending && !isChangingConfigurations()) {
            cancelLocation();
        }
    }

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        if (locationPermissionPending) state.putBoolean(LOCATION_PERMISSION_PENDING, true);
        if (isLocationAction()) state.putLong(LOCATION_SESSION_DEADLINE, locationDeadline);
    }

    @Override public void onBackPressed() {
        if (isLocationAction()) {
            cancelLocation();
        } else {
            super.onBackPressed();
        }
    }

    @Override protected void onDestroy() {
        stopLocation();
        if (isLocationAction() && !isChangingConfigurations() && !finished) cancelLocation();
        super.onDestroy();
    }

    private void cancelLocation() {
        result("cancel");
    }

    private boolean hasLocationPermission() {
        return checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
                || checkSelfPermission(Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED;
    }

    private void locate() {
        if (hasLocationPermission()) {
            beginLocation();
            return;
        }
        try {
            locationPermissionPending = true;
            requestPermissions(new String[]{Manifest.permission.ACCESS_FINE_LOCATION,
                    Manifest.permission.ACCESS_COARSE_LOCATION}, LOCATION_PERMISSION_REQUEST);
        } catch (RuntimeException e) {
            result("error:Standortzugriff konnte nicht angefragt werden");
        }
    }

    @Override public void onRequestPermissionsResult(int request, String[] permissions, int[] grants) {
        super.onRequestPermissionsResult(request, permissions, grants);
        if (request != LOCATION_PERMISSION_REQUEST || !isLocationAction() || finished || isFinishing()) return;
        locationPermissionPending = false;
        if (grants.length == 0) cancelLocation();
        else if (!hasLocationPermission()) result("error:Standortzugriff nicht erlaubt");
        else if (locationResumed) beginLocation(); // Otherwise onResume starts the lookup.
    }

    private void beginLocation() {
        try {
            location = (LocationManager) getSystemService(LOCATION_SERVICE);
            boolean fine = checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED;
            String provider = location != null && fine && location.isProviderEnabled(LocationManager.GPS_PROVIDER)
                    ? LocationManager.GPS_PROVIDER : LocationManager.NETWORK_PROVIDER;
            if (location == null || !location.isProviderEnabled(provider)) {
                result("error:Standortdienst nicht verfügbar");
                return;
            }
            listener = new LocationListener() {
                @Override public void onLocationChanged(Location fix) {
                    if (listener == this) result(String.format(Locale.US, "Koordinaten: %.5f, %.5f",
                            fix.getLatitude(), fix.getLongitude()));
                }
                @Override public void onProviderEnabled(String provider) {}
                @Override public void onProviderDisabled(String provider) {
                    if (listener == this) result("error:Standortdienst nicht verfügbar");
                }
                @Override public void onStatusChanged(String provider, int status, Bundle extras) {}
            };
            location.requestLocationUpdates(provider, 0, 0, listener, Looper.getMainLooper());
            locationHandler.postDelayed(locationTimeout, LOCATION_TIMEOUT_MS);
        } catch (RuntimeException e) {
            result("error:Standort konnte nicht ermittelt werden");
        }
    }

    private void stopLocation() {
        locationPermissionPending = false;
        locationHandler.removeCallbacks(locationTimeout);
        if (location != null && listener != null) {
            try {
                location.removeUpdates(listener);
            } catch (RuntimeException ignored) {
                // Permission or location service may have been lost during the request.
            }
        }
        listener = null;
        location = null;
        if (unregisterLocationBack != null) {
            unregisterLocationBack.run();
            unregisterLocationBack = null;
        }
    }

    // Keep platform Back API types off the API 23–32 path.
    private static final class Api33 {
        static Runnable registerBackCallback(BridgeActivity activity) {
            OnBackInvokedDispatcher dispatcher = activity.getOnBackInvokedDispatcher();
            OnBackInvokedCallback callback = activity::cancelLocation;
            dispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, callback);
            return () -> dispatcher.unregisterOnBackInvokedCallback(callback);
        }
    }
    private String exportName() {
        String name = getIntent().getStringExtra("filename");
        if (name == null || !name.startsWith(token + "_") || !BridgeProvider.isExport(name)
                || ("print".equals(action) && !name.endsWith(".pdf"))) {
            throw new IllegalArgumentException("Ungültiger Dateiname für die Freigabe");
        }
        return name;
    }
    private void share() {
        String name = exportName();
        Uri file = uri(name);
        Intent share = new Intent(Intent.ACTION_SEND);
        share.setType(BridgeProvider.mimeType(name));
        share.putExtra(Intent.EXTRA_STREAM, file);
        share.setClipData(ClipData.newRawUri(name.substring(33), file));
        share.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        startActivity(Intent.createChooser(share, name.endsWith(".pdf") ? "PDF teilen" : "Datei teilen"));
        finish();
    }
    private void print(){String name=exportName();File src=new File(dir,name);PrintManager pm=(PrintManager)getSystemService(PRINT_SERVICE);pm.print(name.substring(33),new PrintDocumentAdapter(){@Override public void onLayout(PrintAttributes old,PrintAttributes now,CancellationSignal cancel,LayoutResultCallback cb,Bundle extras){if(cancel.isCanceled()){cb.onLayoutCancelled();return;}cb.onLayoutFinished(new PrintDocumentInfo.Builder(name.substring(33)).setContentType(PrintDocumentInfo.CONTENT_TYPE_DOCUMENT).setPageCount(PrintDocumentInfo.PAGE_COUNT_UNKNOWN).build(),true);}@Override public void onWrite(PageRange[] pages,ParcelFileDescriptor fd,CancellationSignal cancel,WriteResultCallback cb){try(InputStream in=new FileInputStream(src);OutputStream out=new FileOutputStream(fd.getFileDescriptor())){byte[] b=new byte[32768];int n;while((n=in.read(b))!=-1){if(cancel.isCanceled()){cb.onWriteCancelled();return;}out.write(b,0,n);}cb.onWriteFinished(new PageRange[]{PageRange.ALL_PAGES});}catch(Exception e){cb.onWriteFailed(e.getMessage());}}@Override public void onFinish(){src.delete();finish();}},new PrintAttributes.Builder().setMediaSize(PrintAttributes.MediaSize.ISO_A4).build());}
    private void result(String text) {
        if (finished) return;
        finished = true;
        stopLocation();
        try {
            File tmp = new File(dir, token + ".tmp");
            try (FileOutputStream out = new FileOutputStream(tmp)) {
                out.write(text.getBytes(StandardCharsets.UTF_8));
            }
            if (!tmp.renameTo(new File(dir, token + ".result"))) throw new IOException("Ergebnisdatei");
        } catch (IOException ignored) {}
        finish();
    }
}
