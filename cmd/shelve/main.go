// Command shelve is a small, opinionated static site generator written in Go.
//
// It exists to build one specific site — oneday.comesfrom.space — from its
// existing Jekyll sources, and to serve it with live rebuilds. The supported
// Jekyll subset is defined by the site itself: see docs/requirements.md and
// docs/jelly-surface.md. The subset grows only when the site (or an explicit
// request) needs more.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/kutis96/shelve/internal/pipeline"
	"github.com/kutis96/shelve/internal/server"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "0.1.0-scaffold"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "build":
		fs := flag.NewFlagSet("build", flag.ExitOnError)
		output := fs.String("o", "_site", "output directory")
		fs.Usage = func() { fmt.Fprintln(os.Stderr, "usage: shelve build [flags] [source-dir]") }
		if err := fs.Parse(os.Args[2:]); err != nil {
			return
		}
		if err := pipeline.Build(orDot(fs.Arg(0)), *output); err != nil {
			fail(err)
		}

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := fs.String("a", ":4000", "listen address")
		output := fs.String("o", "_site", "output directory (also used for the initial build)")
		fs.Usage = func() { fmt.Fprintln(os.Stderr, "usage: shelve serve [flags] [source-dir]") }
		if err := fs.Parse(os.Args[2:]); err != nil {
			return
		}
		if err := server.Serve(orDot(fs.Arg(0)), *output, *addr); err != nil {
			fail(err)
		}

	case "version", "--version", "-v":
		fmt.Println("shelve", version)

	default:
		usage()
		os.Exit(2)
	}
}

// orDot returns the argument, or "." when it is empty.
func orDot(s string) string {
	if s == "" {
		return "."
	}
	return s
}

func usage() {
	fmt.Fprint(os.Stderr, `shelve — a small static site generator for oneday.comesfrom.space

usage:
  shelve build [flags] [source-dir]   build the site into the output directory
  shelve serve [flags] [source-dir]   serve with live rebuild on change
  shelve version                      print version

run "shelve <command> -h" for command flags.
`)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "shelve:", err)
	os.Exit(1)
}
