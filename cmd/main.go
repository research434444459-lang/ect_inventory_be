package main

import (
	"ect_inventory/internal/server"
	"log"
)

func main() {
	if err := server.New().Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
