package main

import (
	"context"
	"log"

	"group-bot/internal/bootstrap"
)

func main() {
	if err := bootstrap.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
