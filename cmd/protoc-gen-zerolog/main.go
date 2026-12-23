package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/compiler/protogen"

	"github.com/sishui/protoc-gen-zerolog/internal/plugin"
)

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")

	options := &plugin.Options{
		Omitzero:       false,
		DebugRedact:    true,
		SkipDeprecated: false,
	}
	flags := flag.FlagSet{}
	opts := protogen.Options{
		ParamFunc: flags.Set,
	}
	flags.BoolVar(&options.Omitzero, "omitzero", false, "omit zero values")
	flags.BoolVar(&options.DebugRedact, "debug_redact", true, "redact fields with debug_redact option")
	flags.BoolVar(&options.SkipDeprecated, "skip_deprecated", false, "skip deprecated fields")

	flag.Parse()
	if *showVersion {
		fmt.Fprintf(os.Stdout, "%s %s\n", filepath.Base(os.Args[0]), plugin.GetVersion())
		return
	}

	opts.Run(plugin.Run(options))
}
