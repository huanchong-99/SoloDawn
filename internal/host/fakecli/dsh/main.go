package main

import (
	"os"

	"github.com/huanchong-99/SoloDawn/internal/host/fakecli"
)

func main() {
	os.Exit(fakecli.Run("dsh", "0.2.2-rc.5", os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
