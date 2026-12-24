// Command gorf starts gorf projects and apps.
//
//	go install github.com/go-gorf/gorf/cmd/gorf@latest
//	gorf init shop
//	cd shop && gorf run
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
