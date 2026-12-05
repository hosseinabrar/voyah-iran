package main

import (
	"os"
	"voyah/remote/internal/hardening"
	"voyah/remote/internal/vehicle"
)

func main() { hardening.Process(); os.Exit(vehicle.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
