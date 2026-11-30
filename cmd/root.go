package cmd

import (
	"errors"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/koki-develop/gat/internal/display"
	"github.com/koki-develop/gat/internal/gat"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// processFile handles opening, processing, and closing a single file with proper defer scope
func processFile(g *gat.Gat, w io.Writer, filename string, opts ...gat.PrintOption) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	return g.Print(w, f, opts...)
}

var rootCmd = &cobra.Command{
	Use:   "gat [file]...",
	Short: "cat alternative written in Go",
	Long:  "cat alternative written in Go.",
	RunE: func(cmd *cobra.Command, args []string) (retErr error) {
		ist := term.IsTerminal(int(os.Stdout.Fd()))

		if strings.HasPrefix(flagFormat, "terminal") {
			if !ist {
				if !flagForceColor {
					flagTheme = "noop"
				}
				flagForceBinary = true
				flagNoResize = true
			}
		}

		if flagShowAll {
			flagShowNonPrinting = true
			flagShowEnds = true
			flagShowTabs = true
		}

		displayOpts := &display.Options{
			ShowNonPrinting: flagShowNonPrinting,
			ShowEnds:        flagShowEnds,
			ShowTabs:        flagShowTabs,
		}

		var g *gat.Gat
		if !flagListLangs && !flagListFormats && !flagListThemes {
			var err error
			g, err = gat.New(&gat.Config{
				Language:       flagLang,
				Format:         flagFormat,
				Theme:          flagTheme,
				RenderMarkdown: flagRenderMarkdown,
				ForceColor:     flagForceColor && !ist,
				ForceBinary:    flagForceBinary,
				NoResize:       flagNoResize,
			})
			if err != nil {
				return err
			}
		}

		pagingMode := flagPaging
		if (pagingMode == "auto" || pagingMode == "always") && !flagForceBinary && hasImageFile(args) {
			pagingMode = "never"
		}

		out, closePager, paged, err := openPager(pagingMode, flagPager, ist, os.Stdout, os.Stderr)
		if err != nil {
			return err
		}
		defer func() {
			if paged && errors.Is(retErr, syscall.EPIPE) {
				retErr = nil
			}
			if err := closePager(); err != nil && retErr == nil {
				retErr = err
			}
		}()

		switch {
		case flagListLangs:
			return gat.PrintLanguages(out)
		case flagListFormats:
			return gat.PrintFormats(out)
		case flagListThemes:
			return gat.PrintThemes(out, ist)
		}

		if len(args) == 0 {
			return g.Print(out, os.Stdin, gat.WithPretty(flagPretty), gat.WithMask(flagMaskSecrets), gat.WithDisplay(displayOpts))
		}

		for _, filename := range args {
			if err := processFile(g, out, filename, gat.WithPretty(flagPretty), gat.WithMask(flagMaskSecrets), gat.WithDisplay(displayOpts), gat.WithFilename(filename)); err != nil {
				return err
			}
		}

		return nil
	},
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}
