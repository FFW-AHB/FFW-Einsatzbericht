//go:build android

package main

/*
#include <jni.h>
#include <stdlib.h>
#include <string.h>
static JavaVM *vm;
static jobject activity;
static jmethodID launchMethod;
static void saveContext(JNIEnv *env,jobject obj){
 (*env)->GetJavaVM(env,&vm);
 if(activity) (*env)->DeleteGlobalRef(env,activity);
 activity=(*env)->NewGlobalRef(env,obj);
 jclass cls=(*env)->GetObjectClass(env,obj);
 launchMethod=(*env)->GetMethodID(env,cls,"launchBridge","(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V");
}
static int launchBridge(const char *action,const char *token,const char *file){
 if(!vm||!activity||!launchMethod)return 1;
 JNIEnv *env=NULL;int detach=0;
 if((*vm)->GetEnv(vm,(void**)&env,JNI_VERSION_1_6)!=JNI_OK){if((*vm)->AttachCurrentThread(vm,&env,NULL)!=JNI_OK)return 1;detach=1;}
 jstring a=(*env)->NewStringUTF(env,action),t=(*env)->NewStringUTF(env,token),f=(*env)->NewStringUTF(env,file);
 (*env)->CallVoidMethod(env,activity,launchMethod,a,t,f);
 int error=(*env)->ExceptionCheck(env);if(error)(*env)->ExceptionClear(env);
 (*env)->DeleteLocalRef(env,a);(*env)->DeleteLocalRef(env,t);(*env)->DeleteLocalRef(env,f);
 if(detach)(*vm)->DetachCurrentThread(vm);return error;
}
static int arrLen(JNIEnv *e,jbyteArray a){return (*e)->GetArrayLength(e,a);}
static void readArr(JNIEnv *e,jbyteArray a,void *b,int n){(*e)->GetByteArrayRegion(e,a,0,n,(jbyte*)b);}
static jbyteArray writeArr(JNIEnv *e,const char *s,int n){jbyteArray a=(*e)->NewByteArray(e,n);if(a)(*e)->SetByteArrayRegion(e,a,0,n,(const jbyte*)s);return a;}
*/
import "C"
import (
	"encoding/json"
	"errors"
	"ffw-einsatzbericht/internal/platform"
	"ffw-einsatzbericht/internal/webapp"
	"os"
	"path/filepath"
	"sync"
	"unsafe"
)

var androidApp *webapp.App
var initMu sync.Mutex

func fromBytes(e *C.JNIEnv, a C.jbyteArray) string {
	n := int(C.arrLen(e, a))
	b := make([]byte, n)
	if n > 0 {
		C.readArr(e, a, unsafe.Pointer(&b[0]), C.int(n))
	}
	return string(b)
}
func toBytes(e *C.JNIEnv, s string) C.jbyteArray {
	p := C.CString(s)
	defer C.free(unsafe.Pointer(p))
	return C.writeArr(e, p, C.int(len(s)))
}

//export Java_de_feuerwehr_einsatzbericht_bridge_WebActivity_nativeInit
func Java_de_feuerwehr_einsatzbericht_bridge_WebActivity_nativeInit(e *C.JNIEnv, obj C.jobject, dir C.jbyteArray) C.jbyteArray {
	initMu.Lock()
	defer initMu.Unlock()
	C.saveContext(e, obj)
	root := fromBytes(e, dir)
	os.Setenv("FILESDIR", root)
	platform.SetAndroidLauncher(func(action, token, file string) error {
		a, t, f := C.CString(action), C.CString(token), C.CString(file)
		defer C.free(unsafe.Pointer(a))
		defer C.free(unsafe.Pointer(t))
		defer C.free(unsafe.Pointer(f))
		if C.launchBridge(a, t, f) != 0 {
			return errors.New("Android-Bridge konnte nicht geöffnet werden")
		}
		return nil
	})
	app, err := webapp.New(filepath.Join(root, "ffw-einsatzbericht"), resources)
	if err != nil {
		return toBytes(e, "Anwendungsstart fehlgeschlagen: "+err.Error())
	}
	androidApp = app
	return toBytes(e, app.HTML())
}

//export Java_de_feuerwehr_einsatzbericht_bridge_WebActivity_nativeInvoke
func Java_de_feuerwehr_einsatzbericht_bridge_WebActivity_nativeInvoke(e *C.JNIEnv, _ C.jobject, raw C.jbyteArray) C.jbyteArray {
	msg := fromBytes(e, raw)
	initMu.Lock()
	app := androidApp
	initMu.Unlock()
	if app == nil {
		var q webapp.Request
		_ = json.Unmarshal([]byte(msg), &q)
		b, _ := json.Marshal(webapp.Response{ID: q.ID, Error: "Anwendung nicht initialisiert"})
		return toBytes(e, string(b))
	}
	return toBytes(e, app.Handle(msg))
}
func main() {}
