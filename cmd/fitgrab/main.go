package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Worrieddinosaur/fitgrab/internal/opener"
	"github.com/Worrieddinosaur/fitgrab/internal/tui"
)

func main() {
	var initialInput string
	if len(os.Args) > 1 {
		initialInput = strings.Join(os.Args[1:], " ")
	}

	res, err := tui.Run(initialInput)
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro ao executar interface: %v\n", err)
		os.Exit(1)
	}
	if res.SavedPath == "" {
		return
	}

	fmt.Printf("Links salvos em: %s (%d links)\n", res.SavedPath, res.LinkCount)
	if res.OpenFile {
		if err := opener.Open(res.SavedPath); err != nil {
			fmt.Fprintf(os.Stderr, "não foi possível abrir o arquivo automaticamente: %v\n", err)
		}
	}
}
