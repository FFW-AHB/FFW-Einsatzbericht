//go:build darwin && !ios

#import <AppKit/AppKit.h>
void ffwMacSave(const char *path){NSString *source=[[NSString alloc]initWithUTF8String:path];dispatch_async(dispatch_get_main_queue(),^{NSSavePanel *panel=[NSSavePanel savePanel];panel.nameFieldStringValue=source.lastPathComponent;[panel beginWithCompletionHandler:^(NSModalResponse result){if(result==NSModalResponseOK){NSURL *from=[NSURL fileURLWithPath:source];NSURL *to=panel.URL;NSError *err=nil;NSData *data=[NSData dataWithContentsOfURL:from options:0 error:&err];if(!data||![data writeToURL:to options:NSDataWritingAtomic error:&err]){NSAlert *alert=[NSAlert alertWithError:err];[alert runModal];}}[source release];}];});}
