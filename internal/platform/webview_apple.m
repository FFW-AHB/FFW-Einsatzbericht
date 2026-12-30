//go:build darwin

#import <TargetConditionals.h>
#import <Foundation/Foundation.h>
#import <WebKit/WebKit.h>
#if TARGET_OS_IPHONE
#import <UIKit/UIKit.h>
#else
#import <AppKit/AppKit.h>
#endif
extern void ffwWebMessage(char *);
static WKWebView *web;
static NSString *page;
#if !TARGET_OS_IPHONE
static BOOL smokeMode;
extern void ffwMacWindowResized(int width, int height);
static int initialWidth = 1000, initialHeight = 850;
void ffwMacSetInitialSize(int width, int height) {
    initialWidth = width;
    initialHeight = height;
}
#endif
@interface FFWWebHandler : NSObject <WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate>
@end
static FFWWebHandler *handler;
#if TARGET_OS_IPHONE
static UIViewController *controller;
#else
static NSWindow *window;
#endif
@implementation FFWWebHandler
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
#if !TARGET_OS_IPHONE
    if(smokeMode && m.frameInfo.isMainFrame && [m.name isEqualToString:@"ffwSmoke"]){fprintf(stderr,"WebView smoke: %s\n",[m.body UTF8String]);[NSApp terminate:nil];return;}
#endif
    if(m.frameInfo.isMainFrame && [m.name isEqualToString:@"ffw"] && [m.body isKindOfClass:NSString.class]) ffwWebMessage((char *)[(NSString *)m.body UTF8String]);
}
#if !TARGET_OS_IPHONE
- (void)webView:(WKWebView *)v didFinishNavigation:(WKNavigation *)navigation {
    if(!smokeMode)return;
    NSString *test=@"(async()=>{try{for(let i=0;i<60&&!document.querySelector('.hero');i++)await new Promise(r=>setTimeout(r,100));if(!document.querySelector('.hero'))throw Error('Startseite fehlt');for(const type of ['einsatz','sicherheitswache','uebung']){const r=await rpc('new',{type});showEditor(r,'home');if(!document.querySelector('.editor details'))throw Error(type+' fehlt');if(type==='sicherheitswache'){const list=[...document.querySelectorAll('details')];const section=list.find(x=>x.querySelector('summary').textContent.includes('Unterschriften'));section.open=true;[...section.querySelectorAll('button')].find(x=>x.textContent.includes('Tippen zum')).click();await new Promise(r=>setTimeout(r,100));if(!document.querySelector('ffw-signature canvas')?.width)throw Error('Canvas fehlt');document.querySelector('dialog').close();}await nav('home');}window.webkit.messageHandlers.ffwSmoke.postMessage('PASS');}catch(e){window.webkit.messageHandlers.ffwSmoke.postMessage('FAIL '+e.message);}})()";
    [v evaluateJavaScript:test completionHandler:^(id value,NSError *error){if(error)fprintf(stderr,"WebView smoke evaluation: %s\n",error.localizedDescription.UTF8String);}];
}
#endif
- (void)webView:(WKWebView *)v decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))done {
    // Only the embedded document; never expose the privileged bridge to remote pages.
    NSURL *url=a.request.URL;
    BOOL local=[url.absoluteString isEqualToString:@"about:blank"];
    done(local && (a.targetFrame == nil || a.targetFrame.isMainFrame) ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView *)v runJavaScriptConfirmPanelWithMessage:(NSString *)message initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(BOOL))done {
#if TARGET_OS_IPHONE
    UIAlertController *a=[UIAlertController alertControllerWithTitle:@"Feuerwehr Berichte" message:message preferredStyle:UIAlertControllerStyleAlert];
    [a addAction:[UIAlertAction actionWithTitle:@"Abbrechen" style:UIAlertActionStyleCancel handler:^(UIAlertAction *x){done(NO);}]];
    [a addAction:[UIAlertAction actionWithTitle:@"OK" style:UIAlertActionStyleDefault handler:^(UIAlertAction *x){done(YES);}]];
    [controller presentViewController:a animated:YES completion:nil];
#else
    NSAlert *a=[[NSAlert alloc]init];a.messageText=message;[a addButtonWithTitle:@"OK"];[a addButtonWithTitle:@"Abbrechen"];done([a runModal]==NSAlertFirstButtonReturn);[a release];
#endif
}
#if !TARGET_OS_IPHONE
- (void)webView:(WKWebView *)v runOpenPanelWithParameters:(WKOpenPanelParameters *)parameters initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSArray<NSURL *> *))done {
    NSOpenPanel *p=[NSOpenPanel openPanel];p.allowsMultipleSelection=parameters.allowsMultipleSelection;p.canChooseDirectories=NO;p.canChooseFiles=YES;[p beginSheetModalForWindow:window completionHandler:^(NSModalResponse result){done(result==NSModalResponseOK?p.URLs:nil);}];
}
#endif
@end
static WKWebView *makeWeb(CGRect frame) {
    WKWebViewConfiguration *config=[WKWebViewConfiguration new];config.websiteDataStore=[WKWebsiteDataStore nonPersistentDataStore];handler=[FFWWebHandler new];[config.userContentController addScriptMessageHandler:handler name:@"ffw"];
#if !TARGET_OS_IPHONE
    if(smokeMode)[config.userContentController addScriptMessageHandler:handler name:@"ffwSmoke"];
#endif
    WKWebView *w=[[WKWebView alloc]initWithFrame:frame configuration:config];[config release];w.navigationDelegate=handler;w.UIDelegate=handler;[w loadHTMLString:page baseURL:nil];return w;
}
#if TARGET_OS_IPHONE
@interface FFWWebSceneDelegate : UIResponder <UIWindowSceneDelegate>
@property(nonatomic,retain) UIWindow *window;
@end
@implementation FFWWebSceneDelegate
- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session options:(UISceneConnectionOptions *)options {
    if(![scene isKindOfClass:UIWindowScene.class])return;
    self.window=[[[UIWindow alloc]initWithWindowScene:(UIWindowScene *)scene]autorelease];controller=[UIViewController new];web=makeWeb(self.window.bounds);controller.view=web;web.scrollView.contentInsetAdjustmentBehavior=UIScrollViewContentInsetAdjustmentNever;self.window.rootViewController=controller;[self.window makeKeyAndVisible];
}
- (void)sceneWillResignActive:(UIScene *)scene {[web evaluateJavaScript:@"window.FFWFlush && window.FFWFlush()" completionHandler:nil];}
@end
@interface FFWWebAppDelegate : UIResponder <UIApplicationDelegate>
@end
@implementation FFWWebAppDelegate
- (UISceneConfiguration *)application:(UIApplication *)application configurationForConnectingSceneSession:(UISceneSession *)s options:(UISceneConnectionOptions *)o {UISceneConfiguration *c=[[[UISceneConfiguration alloc]initWithName:@"Default Configuration" sessionRole:s.role]autorelease];c.delegateClass=FFWWebSceneDelegate.class;return c;}
@end
#else
@interface FFWWebAppDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate> {
    NSSize liveResizeStart;
}
@end
@implementation FFWWebAppDelegate
- (void)applicationDidFinishLaunching:(NSNotification *)n {
    NSWindowStyleMask style = NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
        NSWindowStyleMaskResizable | NSWindowStyleMaskMiniaturizable;
    NSRect content = NSMakeRect(0, 0, initialWidth, initialHeight);
    NSScreen *screen = NSScreen.mainScreen;
    NSRect area = NSZeroRect;
    if (screen) {
        area = screen.visibleFrame;
        NSRect frame = [NSWindow frameRectForContentRect:content styleMask:style];
        content.size.width = MAX(1, MIN(content.size.width, area.size.width - (frame.size.width - content.size.width)));
        content.size.height = MAX(1, MIN(content.size.height, area.size.height - (frame.size.height - content.size.height)));
    }
    window = [[NSWindow alloc] initWithContentRect:content styleMask:style backing:NSBackingStoreBuffered defer:NO];
    window.title = @"Feuerwehr Berichte";
    web = makeWeb(window.contentView.bounds);
    window.contentView = web;
    if (screen) {
        NSRect frame = window.frame;
        [window setFrameOrigin:NSMakePoint(NSMidX(area) - frame.size.width / 2, NSMidY(area) - frame.size.height / 2)];
    } else {
        [window center];
    }
    window.delegate = self;
    [window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}
- (void)windowWillStartLiveResize:(NSNotification *)n {
    liveResizeStart = [window contentRectForFrameRect:window.frame].size;
}
- (void)windowDidEndLiveResize:(NSNotification *)n {
    if (window.isMiniaturized || window.isZoomed || (window.styleMask & NSWindowStyleMaskFullScreen)) return;
    NSSize size = [window contentRectForFrameRect:window.frame].size;
    if (!NSEqualSizes(liveResizeStart, size)) {
        ffwMacWindowResized((int)(size.width + 0.5), (int)(size.height + 0.5));
    }
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender{return YES;}
@end
#endif
void ffwWebRun(const char *html) {@autoreleasepool {page=[[NSString alloc]initWithUTF8String:html];
#if TARGET_OS_IPHONE
    char appName[] = "FFW-Einsatzbericht";
    char *argv[] = {appName, NULL};
    UIApplicationMain(1,argv,nil,NSStringFromClass(FFWWebAppDelegate.class));
#else
    smokeMode=getenv("FFW_WEB_SMOKE")!=NULL && getenv("FFW_DATA_DIR")!=NULL;[NSApplication sharedApplication];[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];FFWWebAppDelegate *delegate=[FFWWebAppDelegate new];NSApp.delegate=delegate;[NSApp run];[delegate release];
#endif
}}
void ffwWebReply(const char *json) {NSString *payload=[[NSString alloc]initWithUTF8String:json];dispatch_async(dispatch_get_main_queue(),^{NSString *script=[NSString stringWithFormat:@"window.ffwReply(%@)",payload];[web evaluateJavaScript:script completionHandler:nil];[payload release];});}
char *ffwWebRoot(void) {@autoreleasepool {
#if TARGET_OS_IPHONE
    NSString *root=[NSSearchPathForDirectoriesInDomains(NSDocumentDirectory,NSUserDomainMask,YES) firstObject];root=[root stringByAppendingPathComponent:@"ffw-einsatzbericht"];
#else
    NSString *root=[NSHomeDirectory() stringByAppendingPathComponent:@"Library/Preferences/ffw-einsatzbericht"];
#endif
    return root?strdup(root.UTF8String):NULL;
}}
