package de.feuerwehr.einsatzbericht.bridge;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.os.Build;
import android.os.Bundle;
import android.webkit.*;
import android.window.OnBackInvokedCallback;
import android.window.OnBackInvokedDispatcher;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public final class WebActivity extends Activity {
    static { System.loadLibrary("ffw_einsatzbericht"); }
    private native byte[] nativeInit(byte[] root);
    private native byte[] nativeInvoke(byte[] json);
    private WebView web;
    private boolean backRequestPending;
    private Runnable unregisterBackCallback;
    private final ExecutorService pool=Executors.newCachedThreadPool();
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        web=new WebView(this);setContentView(web);
        WebSettings settings=web.getSettings();settings.setJavaScriptEnabled(true);settings.setAllowFileAccess(false);settings.setAllowContentAccess(false);settings.setBlockNetworkLoads(true);settings.setDomStorageEnabled(false);
        web.setWebViewClient(new WebViewClient(){ @Override public boolean shouldOverrideUrlLoading(WebView w,WebResourceRequest r){return true;} });
        web.setWebChromeClient(new WebChromeClient(){
          @Override public boolean onJsConfirm(WebView v,String url,String message,JsResult result){new AlertDialog.Builder(WebActivity.this).setMessage(message).setPositiveButton("OK",(dialog,which)->result.confirm()).setNegativeButton("Abbrechen",(dialog,which)->result.cancel()).setOnCancelListener(dialog->result.cancel()).show();return true;}
          @Override public boolean onShowFileChooser(WebView w,ValueCallback<android.net.Uri[]> cb,FileChooserParams p){if(pendingFile!=null)pendingFile.onReceiveValue(null);WebActivity.this.pendingFile=cb;try{startActivityForResult(p.createIntent(),101);return true;}catch(Exception e){pendingFile=null;cb.onReceiveValue(null);return false;}}
        });
        web.addJavascriptInterface(new JSBridge(),"FFWNative");
        String html=new String(nativeInit(getFilesDir().getAbsolutePath().getBytes(StandardCharsets.UTF_8)),StandardCharsets.UTF_8);
        web.loadDataWithBaseURL(null,html,"text/html","UTF-8",null);
    }
    public final class JSBridge {
        @JavascriptInterface public void postMessage(String raw){pool.execute(()->{String reply=new String(nativeInvoke(raw.getBytes(StandardCharsets.UTF_8)),StandardCharsets.UTF_8);runOnUiThread(()->{if(!isDestroyed())web.evaluateJavascript("window.ffwReply("+reply+")",null);});});}
        @JavascriptInterface public void setBackEnabled(boolean enabled) {
            if (Build.VERSION.SDK_INT >= 33) runOnUiThread(() -> updateBackCallback(enabled));
        }
    }
    private ValueCallback<android.net.Uri[]> pendingFile;
    @Override protected void onActivityResult(int request,int result,Intent data){super.onActivityResult(request,result,data);if(request==101&&pendingFile!=null){ValueCallback<android.net.Uri[]> c=pendingFile;pendingFile=null;c.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result,data));}}
    public void launchBridge(String action,String token,String filename){runOnUiThread(()->{Intent i=new Intent(this,BridgeActivity.class);i.putExtra("action",action);i.putExtra("token",token);i.putExtra("filename",filename);startActivity(i);});}
    @Override protected void onPause(){if(web!=null)web.evaluateJavascript("window.FFWFlush && window.FFWFlush()",null);super.onPause();}
    @Override public void onBackPressed() { dispatchBack(); }

    private void dispatchBack() {
        if (backRequestPending || isFinishing() || isDestroyed()) return;
        if (web == null) {
            super.onBackPressed();
            return;
        }
        backRequestPending = true;
        web.evaluateJavascript("typeof window.FFWBack === 'function' && window.FFWBack()", handled -> {
            backRequestPending = false;
            if ("false".equals(handled) && !isFinishing() && !isDestroyed()) super.onBackPressed();
        });
    }

    private void updateBackCallback(boolean enabled) {
        if (Build.VERSION.SDK_INT < 33 || isFinishing() || isDestroyed()) return;
        if (enabled && unregisterBackCallback == null) {
            unregisterBackCallback = Api33.registerBackCallback(this);
        } else if (!enabled) {
            clearBackCallback();
        }
    }

    private void clearBackCallback() {
        if (unregisterBackCallback != null) {
            unregisterBackCallback.run();
            unregisterBackCallback = null;
        }
    }

    // Keep API-33 types out of the Activity's fields and legacy execution path.
    private static final class Api33 {
        static Runnable registerBackCallback(WebActivity activity) {
            OnBackInvokedDispatcher dispatcher = activity.getOnBackInvokedDispatcher();
            OnBackInvokedCallback callback = activity::dispatchBack;
            dispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, callback);
            return () -> dispatcher.unregisterOnBackInvokedCallback(callback);
        }
    }

    @Override protected void onDestroy(){clearBackCallback();pool.shutdown();if(web!=null){web.removeJavascriptInterface("FFWNative");web.destroy();}super.onDestroy();}
}
