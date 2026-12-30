//go:build linux && !android

package platform

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <stdlib.h>
#include <string.h>

static char *ffwChooseDestination(const char *name) {
	const char *extension = strrchr(name, '.');
	int cert = extension && strcmp(extension, ".pem") == 0;
	int backup = extension && strcmp(extension, ".p12") == 0;
	GtkFileChooserNative *dialog = gtk_file_chooser_native_new(
		cert ? "Signaturzertifikat speichern" : backup ? "Signatur-Backup speichern" : "PDF speichern oder teilen", NULL, GTK_FILE_CHOOSER_ACTION_SAVE,
		"Speichern", "Abbrechen");
	gtk_file_chooser_set_current_name(GTK_FILE_CHOOSER(dialog), name);
	gtk_file_chooser_set_do_overwrite_confirmation(GTK_FILE_CHOOSER(dialog), TRUE);
	GtkFileFilter *filter = gtk_file_filter_new();
	gtk_file_filter_set_name(filter, cert ? "Signaturzertifikate" : backup ? "Signatur-Backups" : "PDF-Dokumente");
	if (!cert && !backup) gtk_file_filter_add_mime_type(filter, "application/pdf");
	gtk_file_filter_add_pattern(filter, cert ? "*.pem" : backup ? "*.p12" : "*.pdf");
	gtk_file_chooser_add_filter(GTK_FILE_CHOOSER(dialog), filter);
	char *result = NULL;
	if (gtk_native_dialog_run(GTK_NATIVE_DIALOG(dialog)) == GTK_RESPONSE_ACCEPT)
		result = gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(dialog));
	g_object_unref(dialog);
	return result;
}
*/
import "C"

import (
	"path/filepath"
	"unsafe"
)

func Share(path string) (bool, error) {
	name := C.CString(filepath.Base(path))
	defer C.free(unsafe.Pointer(name))
	selected := C.ffwChooseDestination(name)
	if selected == nil {
		return true, nil
	}
	defer C.g_free(C.gpointer(selected))
	destination := C.GoString(selected)
	if filepath.Clean(destination) == filepath.Clean(path) {
		return true, nil
	}
	return true, copyExport(path, destination)
}
