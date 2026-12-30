#import <UIKit/UIKit.h>
#import <CoreLocation/CoreLocation.h>
#import <Foundation/Foundation.h>

int ffwPDFIdentityExcludeBackup(const char *path) {
    @autoreleasepool {
        NSString *directory = [NSString stringWithUTF8String:path];
        if (directory == nil) return 1;
        NSURL *url = [NSURL fileURLWithPath:directory isDirectory:YES];
        if (![url setResourceValue:@YES forKey:NSURLIsExcludedFromBackupKey error:NULL]) return 1;
        id excluded = nil;
        if (![url getResourceValue:&excluded forKey:NSURLIsExcludedFromBackupKey error:NULL]) return 1;
        return [excluded boolValue] ? 0 : 1;
    }
}
extern void ffwPhotoResult(void *, int, char *);
extern void ffwLocationResult(char *, char *);
static UIViewController *topController(void) {
    UIWindow *window = nil;
    for (UIScene *scene in UIApplication.sharedApplication.connectedScenes) {
        if (![scene isKindOfClass:UIWindowScene.class] || scene.activationState != UISceneActivationStateForegroundActive) continue;
        for (UIWindow *w in ((UIWindowScene *)scene).windows) if (w.isKeyWindow) { window=w; break; }
    }
    if (!window) window=UIApplication.sharedApplication.delegate.window;
    UIViewController *vc=window.rootViewController;
    while (vc.presentedViewController) vc=vc.presentedViewController;
    return vc;
}
@interface FFWPhoto : NSObject <UIImagePickerControllerDelegate,UINavigationControllerDelegate>
@end
static FFWPhoto *photoDelegate;
@implementation FFWPhoto
- (void)imagePickerControllerDidCancel:(UIImagePickerController *)picker {
    [picker dismissViewControllerAnimated:YES completion:^{ffwPhotoResult(NULL,0,NULL);}];
}
- (void)imagePickerController:(UIImagePickerController *)picker didFinishPickingMediaWithInfo:(NSDictionary<UIImagePickerControllerInfoKey,id> *)info {
    UIImage *im=info[UIImagePickerControllerOriginalImage];
    CGSize sz=im.size;
    if (!im || sz.width <= 0 || sz.height <= 0) {
        [picker dismissViewControllerAnimated:YES completion:^{ffwPhotoResult(NULL,0,"Foto konnte nicht gelesen werden.");}];
        return;
    }
    CGFloat scale=MIN(1.0,1600.0/MAX(sz.width,sz.height));
    sz=CGSizeMake(MAX(1.0,sz.width*scale),MAX(1.0,sz.height*scale));
    UIGraphicsBeginImageContextWithOptions(sz,YES,1.0);
    // UIImage drawing applies imageOrientation (including mirrors). The new
    // context image is upright and does not carry the source EXIF transform.
    [im drawInRect:CGRectMake(0,0,sz.width,sz.height)];
    NSData *data=UIImageJPEGRepresentation(UIGraphicsGetImageFromCurrentImageContext(),0.8);
    UIGraphicsEndImageContext();
    [picker dismissViewControllerAnimated:YES completion:^{if(data) ffwPhotoResult((void*)data.bytes,(int)data.length,NULL); else ffwPhotoResult(NULL,0,"Foto konnte nicht gelesen werden.");}];
}
@end
void ffwPhoto(int camera) {
    dispatch_async(dispatch_get_main_queue(), ^{
        UIImagePickerControllerSourceType source=camera?UIImagePickerControllerSourceTypeCamera:UIImagePickerControllerSourceTypePhotoLibrary;
        NSString *usage=camera?@"NSCameraUsageDescription":@"NSPhotoLibraryUsageDescription";
        if(![NSBundle.mainBundle objectForInfoDictionaryKey:usage]){ffwPhotoResult(NULL,0,"App-Berechtigung fehlt in Info.plist.");return;}
        if(![UIImagePickerController isSourceTypeAvailable:source]){ffwPhotoResult(NULL,0,"Fotoquelle nicht verfügbar.");return;}
        UIViewController *vc=topController();if(!vc){ffwPhotoResult(NULL,0,"Kein aktives Fenster.");return;}
        if(!photoDelegate)photoDelegate=[FFWPhoto new];
        UIImagePickerController *picker=[UIImagePickerController new];picker.sourceType=source;picker.delegate=photoDelegate;
        picker.modalPresentationStyle=UIModalPresentationFullScreen;
        [vc presentViewController:picker animated:YES completion:nil];
        [picker release];
    });
}
@interface FFWLocation : NSObject <CLLocationManagerDelegate>
@property(nonatomic,retain) CLLocationManager *manager;
@property(nonatomic,assign) BOOL pending;
@property(nonatomic,assign) NSUInteger generation;
@end
static FFWLocation *locator;
@implementation FFWLocation
- (void)fail:(char*)msg { if(!self.pending)return;self.pending=NO;[self.manager stopUpdatingLocation];ffwLocationResult(NULL,msg); }
- (void)handleAuthorization:(CLAuthorizationStatus)s {
    if(!self.pending)return;
    CLLocationManager *manager=self.manager;
    if(s==kCLAuthorizationStatusAuthorizedWhenInUse||s==kCLAuthorizationStatusAuthorizedAlways)[manager requestLocation];
    else if(s==kCLAuthorizationStatusDenied||s==kCLAuthorizationStatusRestricted)[self fail:"Standortzugriff nicht erlaubt."];
}
- (void)locationManagerDidChangeAuthorization:(CLLocationManager*)manager { [self handleAuthorization:manager.authorizationStatus]; }
- (void)locationManager:(CLLocationManager*)manager didUpdateLocations:(NSArray<CLLocation*>*)locations {
    if(!self.pending||!locations.count)return;self.pending=NO;
    CLLocationCoordinate2D c=locations.lastObject.coordinate;
    NSString *s=[NSString stringWithFormat:@"Koordinaten: %.5f, %.5f",c.latitude,c.longitude];
    ffwLocationResult((char*)s.UTF8String,NULL);
}
- (void)locationManager:(CLLocationManager*)manager didFailWithError:(NSError*)error {[self fail:(char*)error.localizedDescription.UTF8String];}
@end
void ffwLocation(void){dispatch_async(dispatch_get_main_queue(), ^{
    if(![NSBundle.mainBundle objectForInfoDictionaryKey:@"NSLocationWhenInUseUsageDescription"]){ffwLocationResult(NULL,"Standortberechtigung fehlt in Info.plist.");return;}
    if(!locator){locator=[FFWLocation new];locator.manager=[[[CLLocationManager alloc]init]autorelease];locator.manager.delegate=locator;locator.manager.desiredAccuracy=kCLLocationAccuracyBest;}
    locator.pending=YES;NSUInteger generation=++locator.generation;CLAuthorizationStatus s=locator.manager.authorizationStatus;
    if(s==kCLAuthorizationStatusNotDetermined)[locator.manager requestWhenInUseAuthorization];else [locator handleAuthorization:s];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,30*NSEC_PER_SEC),dispatch_get_main_queue(),^{if(locator.generation==generation)[locator fail:"Standortabfrage: Zeitüberschreitung."];});
});}
void ffwShare(const char *path,int print){NSString *p=[[NSString alloc]initWithUTF8String:path];dispatch_async(dispatch_get_main_queue(), ^{
    UIViewController *vc=topController();NSURL *url=[NSURL fileURLWithPath:p];
    if(print){UIPrintInteractionController *c=UIPrintInteractionController.sharedPrintController;c.printingItem=url;if(UIDevice.currentDevice.userInterfaceIdiom==UIUserInterfaceIdiomPad){[c presentFromRect:CGRectMake(vc.view.bounds.size.width/2,vc.view.bounds.size.height/2,1,1) inView:vc.view animated:YES completionHandler:nil];}else{[c presentAnimated:YES completionHandler:nil];}}
    else {UIActivityViewController *a=[[UIActivityViewController alloc]initWithActivityItems:@[url] applicationActivities:nil];a.popoverPresentationController.sourceView=vc.view;a.popoverPresentationController.sourceRect=CGRectMake(CGRectGetMidX(vc.view.bounds),CGRectGetMidY(vc.view.bounds),1,1);[vc presentViewController:a animated:YES completion:nil];[a release];}
    [p release];
});}

int ffwExcludeBackup(const char *path){@autoreleasepool { NSURL *u=[NSURL fileURLWithPath:[NSString stringWithUTF8String:path]]; NSError *error=nil;return [u setResourceValue:@YES forKey:NSURLIsExcludedFromBackupKey error:&error]?0:1;}}
