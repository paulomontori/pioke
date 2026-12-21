package main

import (
	"os"

	"pioke/pkg/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
