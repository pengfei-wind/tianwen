package main

import (
	"fmt"
	"os"

	"tw_wind/lib/admin"
)

func main() {
	if err := admin.RunCLI(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}
