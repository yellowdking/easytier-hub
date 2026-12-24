package main

import (
	"fmt"
	"os"

	"github.com/yellowdking/easytier-hub/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
