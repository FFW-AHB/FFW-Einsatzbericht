//go:build linux && !android

#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <jsc/jsc.h>
#include <locale.h>
#include <string.h>
extern void ffwLinuxMessage(char *);
extern void ffwLinuxWindowResized(int width, int height);
static WebKitWebView *view;
static void set_german_locale(void){g_setenv("LANG","de_DE.UTF-8",TRUE);g_setenv("LANGUAGE","de",TRUE);g_setenv("LC_ALL","de_DE.UTF-8",TRUE);setlocale(LC_ALL,"");}
static void message(WebKitUserContentManager *m,WebKitJavascriptResult *r,gpointer p){JSCValue *v=webkit_javascript_result_get_js_value(r);if(jsc_value_is_string(v)){char *s=jsc_value_to_string(v);ffwLinuxMessage(s);g_free(s);}}
static gboolean policy(WebKitWebView *v,WebKitPolicyDecision *d,WebKitPolicyDecisionType t,gpointer p){if(t==WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION||t==WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION){WebKitNavigationAction *a=webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(d));const char *uri=webkit_uri_request_get_uri(webkit_navigation_action_get_request(a));if(uri&&strcmp(uri,"about:blank")==0&&t==WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION)webkit_policy_decision_use(d);else webkit_policy_decision_ignore(d);return TRUE;}return FALSE;}
static gboolean reply(gpointer data){if(view)webkit_web_view_evaluate_javascript(view,(char*)data,-1,NULL,NULL,NULL,NULL,NULL);return G_SOURCE_REMOVE;}
void ffwLinuxReply(const char *json){char *script=g_strdup_printf("window.ffwReply(%s)",json);g_main_context_invoke_full(NULL,G_PRIORITY_DEFAULT,reply,script,g_free);}
static void set_window_icon(GtkWindow *window, const unsigned char *icon, size_t iconLen) {
    if (!icon || !iconLen) return;
    GdkPixbufLoader *loader = gdk_pixbuf_loader_new();
    gboolean ok = gdk_pixbuf_loader_write(loader, icon, iconLen, NULL);
    gboolean closed = gdk_pixbuf_loader_close(loader, NULL);
    if (ok && closed) {
        GdkPixbuf *pixbuf = gdk_pixbuf_loader_get_pixbuf(loader);
        if (pixbuf) gtk_window_set_icon(window, pixbuf);
    }
    g_object_unref(loader);
}
static void set_initial_window_size(GtkWindow *window, int width, int height) {
    GdkDisplay *display = gtk_widget_get_display(GTK_WIDGET(window));
    GdkMonitor *monitor = gdk_display_get_primary_monitor(display);
    if (!monitor) monitor = gdk_display_get_monitor(display, 0);
    if (monitor) {
        GdkRectangle area;
        gdk_monitor_get_workarea(monitor, &area);
        // The window manager may add borders and a title bar outside GTK's client area.
        if (area.width > 0) width = CLAMP(area.width - 16, 1, width);
        if (area.height > 0) height = CLAMP(area.height - 48, 1, height);
    }
    gtk_window_set_default_size(window, width, height);
}

typedef struct {
    GtkWindow *window;
    guint timer, configure_idle;
    gboolean settled;
    int width, height;
    int pending_width, pending_height;
    int configured_width, configured_height;
} WindowResize;

static const GdkWindowState special_states = GDK_WINDOW_STATE_ICONIFIED | GDK_WINDOW_STATE_MAXIMIZED |
    GDK_WINDOW_STATE_FULLSCREEN | GDK_WINDOW_STATE_TILED | GDK_WINDOW_STATE_TOP_TILED |
    GDK_WINDOW_STATE_RIGHT_TILED | GDK_WINDOW_STATE_BOTTOM_TILED | GDK_WINDOW_STATE_LEFT_TILED;

static gboolean is_normal_window(GtkWindow *window) {
    GdkWindow *native = gtk_widget_get_window(GTK_WIDGET(window));
    return native && !(gdk_window_get_state(native) & special_states);
}

static gboolean resize_settled(gpointer data) {
    WindowResize *resize = data;
    resize->timer = 0;
    int width = resize->pending_width, height = resize->pending_height;
    if (resize->settled && (width != resize->width || height != resize->height)) {
        ffwLinuxWindowResized(width, height);
    }
    resize->width = width;
    resize->height = height;
    resize->settled = TRUE;
    return G_SOURCE_REMOVE;
}

static void cancel_resize_timer(WindowResize *resize) {
    if (resize->timer) g_source_remove(resize->timer);
    resize->timer = 0;
}

static void queue_resize(WindowResize *resize, int width, int height) {
    if (!is_normal_window(resize->window)) return;
    cancel_resize_timer(resize);
    resize->pending_width = width;
    resize->pending_height = height;
    resize->timer = g_timeout_add(250, resize_settled, resize);
}

static void queue_current_resize(WindowResize *resize) {
    int width, height;
    gtk_window_get_size(resize->window, &width, &height);
    queue_resize(resize, width, height);
}

static gboolean accept_configure(gpointer data) {
    WindowResize *resize = data;
    resize->configure_idle = 0;
    queue_resize(resize, resize->configured_width, resize->configured_height);
    return G_SOURCE_REMOVE;
}

static void cancel_configure(WindowResize *resize) {
    if (resize->configure_idle) g_source_remove(resize->configure_idle);
    resize->configure_idle = 0;
}

// X11 window managers can send the special-state geometry before the state
// notification. Let GTK dispatch both before accepting the configure size.
static gboolean window_configured(GtkWidget *widget, GdkEventConfigure *event, gpointer data) {
    WindowResize *resize = data;
    resize->configured_width = event->width;
    resize->configured_height = event->height;
    if (!resize->configure_idle) resize->configure_idle = g_idle_add(accept_configure, resize);
    return FALSE;
}

static gboolean window_state_changed(GtkWidget *widget, GdkEventWindowState *event, gpointer data) {
    if (event->changed_mask & special_states) {
        WindowResize *resize = data;
        if (event->new_window_state & special_states) cancel_configure(resize);
        if (resize->timer) {
            cancel_resize_timer(resize);
            resize_settled(resize);
        }
        resize->settled = FALSE;
        if (!(event->new_window_state & special_states)) queue_current_resize(resize);
    }
    return FALSE;
}

static gboolean window_closing(GtkWidget *widget, GdkEvent *event, gpointer data) {
    WindowResize *resize = data;
    if (resize->configure_idle) {
        cancel_configure(resize);
        accept_configure(resize);
    }
    if (resize->timer && resize->settled) {
        cancel_resize_timer(resize);
        resize_settled(resize);
    }
    return FALSE;
}

static void window_destroyed(GtkWidget *widget, gpointer data) {
    cancel_configure(data);
    cancel_resize_timer(data);
    gtk_main_quit();
}

int ffwLinuxRun(const char *html, const unsigned char *icon, size_t iconLen, int width, int height) {
    set_german_locale();
    if (!gtk_init_check(NULL, NULL)) return 1;
    g_set_application_name("Feuerwehr Berichte");
    GtkWidget *window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window), "Feuerwehr Berichte");
    set_window_icon(GTK_WINDOW(window), icon, iconLen);
    set_initial_window_size(GTK_WINDOW(window), width, height);
    WebKitUserContentManager *m=webkit_user_content_manager_new();
    g_signal_connect(m,"script-message-received::ffw",G_CALLBACK(message),NULL);
    webkit_user_content_manager_register_script_message_handler(m,"ffw");
    WebKitWebContext *context=webkit_web_context_new_ephemeral();
    const char *languages[]={"de-DE","de",NULL};
    webkit_web_context_set_preferred_languages(context,languages);
    view=g_object_new(WEBKIT_TYPE_WEB_VIEW,"web-context",context,"user-content-manager",m,NULL);
    g_object_unref(context);
    g_object_unref(m);
    g_signal_connect(view,"decide-policy",G_CALLBACK(policy),NULL);
    gtk_container_add(GTK_CONTAINER(window),GTK_WIDGET(view));

    WindowResize resize = {.window = GTK_WINDOW(window)};
    g_signal_connect(window, "configure-event", G_CALLBACK(window_configured), &resize);
    g_signal_connect(window, "window-state-event", G_CALLBACK(window_state_changed), &resize);
    g_signal_connect(window, "delete-event", G_CALLBACK(window_closing), &resize);
    g_signal_connect(window, "destroy", G_CALLBACK(window_destroyed), &resize);
    webkit_web_view_load_html(view,html,NULL);
    gtk_widget_show_all(window);
    queue_current_resize(&resize);
    gtk_main();
    view=NULL;
    return 0;
}
