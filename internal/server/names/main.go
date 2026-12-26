// Command names writes the script that tells the page what the places of work are called.
package main

import (
	"log"
	"os"

	"github.com/getstackit/trib/internal/server"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: names FILE")
	}
	if err := os.WriteFile(os.Args[1], []byte(server.Names()), 0o644); err != nil {
		log.Fatal(err)
	}
}
