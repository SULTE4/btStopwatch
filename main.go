package main

import (
	"fmt"
	"os"

	"github.com/sulte4/btStopwatch/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "btstopwatch:", err)
		os.Exit(1)
	}
}
