//go:build !android

package main

import (
	"ffw-einsatzbericht/internal/webapp"
	"ffw-einsatzbericht/internal/webhost"
	"log"
	"os"
)

func main() {
	root, err := webhost.DataRoot()
	if err != nil {
		log.Fatal(err)
	}
	window, err := webhost.PrepareWindow(root, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	app, err := webapp.New(root, resources)
	if err != nil {
		log.Fatal(err)
	}
	icon, err := resources.ReadFile("img/FFW-Einsatzbericht-Schild.png")
	if err != nil {
		log.Fatal(err)
	}
	if err := webhost.Run(app.HTML(), icon, app.Handle, window); err != nil {
		log.Fatal(err)
	}
}
