//go:build android

package platform

import (
	"errors"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/photoimage"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var androidLauncher func(string, string, string) error

func SetAndroidLauncher(f func(string, string, string) error) { androidLauncher = f }
func bridgeDir() string                                       { return filepath.Join(os.Getenv("FILESDIR"), "ffw-bridge") }
func launch(action, token, filename string) error {
	if androidLauncher == nil {
		return errors.New("Android-Kontext fehlt")
	}
	return androidLauncher(action, token, filename)
}
func request(action string, done func([]byte, error)) {
	token := model.ID()
	dir := bridgeDir()
	if e := os.MkdirAll(dir, 0700); e != nil {
		done(nil, e)
		return
	}
	if e := launch(action, token, ""); e != nil {
		done(nil, e)
		return
	}
	go func() {
		for i := 0; i < 1200; i++ {
			res, e := os.ReadFile(filepath.Join(dir, token+".result"))
			if e == nil {
				defer os.Remove(filepath.Join(dir, token+".result"))
				defer os.Remove(filepath.Join(dir, token+".jpg"))
				original := filepath.Join(dir, token+".source")
				if action == "gallery" {
					defer os.Remove(original)
				}
				s := string(res)
				switch {
				case s == "cancel":
					done(nil, nil)
				case strings.HasPrefix(s, "error:"):
					done(nil, errors.New(strings.TrimPrefix(s, "error:")))
				case s == "photo" || s == "photo-sampled":
					b, e := photoimage.ReadFile(filepath.Join(dir, token+".jpg"))
					if e == nil && s == "photo-sampled" {
						var source []byte
						source, e = photoimage.ReadFile(original)
						if e == nil {
							b, e = photoimage.SampledJPEG(b, source)
						}
					}
					done(b, e)
				default:
					done(res, nil)
				}
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		done(nil, errors.New("Android-Aktion: Zeitüberschreitung"))
	}()
}
func Camera(done func([]byte, error))       { request("camera", done) }
func Gallery(done func([]byte, error)) bool { request("gallery", done); return true }
func Location(done func(string, error)) {
	request("location", func(b []byte, e error) { done(string(b), e) })
}
func export(path, action string) error {
	dir := bridgeDir()
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	token := model.ID()
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	name := token + "_" + filepath.Base(path)
	if e = os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
		return e
	}
	return launch(action, token, name)
}
func Share(path string) (bool, error) { return true, export(path, "share") }
func Print(path string) error         { return export(path, "print") }

func PrepareStorage(root string) error {
	dir := bridgeDir()
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if info, e := entry.Info(); e == nil && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
	return nil
}
