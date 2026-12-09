package main

import (
	"log"
	"tw_wind/lib/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatalf("%v", err)
	}
}
