package main

import (
	"fmt"
)

// version is set at build time with `-ldflags "-X main.version=..."`.
var version = ""

func main() {
	fmt.Println("Hello, world!", version)
}
