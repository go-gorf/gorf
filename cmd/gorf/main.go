// Command gorf starts gorf projects and apps.
//
//	go install github.com/go-gorf/gorf/cmd/gorf@latest
//	gorf startproject shop
//	cd shop && gorf runserver
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := newRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "gorf:", err)
		os.Exit(1)
	}
}
