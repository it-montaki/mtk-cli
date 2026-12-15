package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/it-montaki/mtk-cli/internal/doctor"
	"github.com/it-montaki/mtk-cli/internal/setup"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Println(version)
	case "doctor":
		fs := flag.NewFlagSet("doctor", flag.ExitOnError)
		workspace := fs.String("workspace", ".", "directory that will contain the repositories")
		_ = fs.Parse(os.Args[2:])
		os.Exit(doctor.Run(context.Background(), *workspace, os.Stdout))
	case "setup":
		fs := flag.NewFlagSet("setup", flag.ExitOnError)
		workspace := fs.String("workspace", ".", "directory that will contain the repositories")
		_ = fs.Parse(os.Args[2:])
		result := setup.Run(context.Background(), setup.Options{Workspace: *workspace})
		fmt.Fprintln(os.Stdout, result.Report)
		os.Exit(result.Code)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: mtk doctor|setup [--workspace DIR]")
}
