package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"tw_wind/lib/admin"
	"tw_wind/lib/app"
)

func main() {
	if len(os.Args) > 1 && strings.EqualFold(os.Args[1], "admin") {
		if err := admin.RunCLI(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "错误: %v\n", err)
			os.Exit(1)
		}
		return
	}

	err := app.RunWithHooks(app.RunHooks{
		OnReady: admin.StartEmbedded,
	})
	if err != nil {
		log.Fatalf("%v", err)
	}
}
