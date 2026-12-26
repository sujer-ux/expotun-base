package main

import (
	"expotun-base/internal/app"
	"fmt"
	"os"
)

func main() {
	a, err := app.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "startup failed:", err)
		os.Exit(1)
	}
	defer a.Close()
}
