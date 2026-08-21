package main

import (
	"fmt"
	"os"

	"dataquery/internal/qf"
)

func main() {
	if err := qf.Run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "qf:", err)
		os.Exit(1)
	}
}
