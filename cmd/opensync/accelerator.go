package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"opensync/internal/accelerator"
)

func acceleratorCommand(ctx context.Context, args []string) error {
	usage := "Usage: opensync accelerator status | install | review <project.opensync>"
	var result any
	var err error
	switch {
	case len(args) == 1 && args[0] == "status":
		result, err = accelerator.Current()
	case len(args) == 1 && args[0] == "install":
		result, err = accelerator.Install(ctx)
	case len(args) == 2 && args[0] == "review":
		result, err = accelerator.Review(ctx, args[1])
	case len(args) == 0 || len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		fmt.Println(usage)
		return nil
	default:
		return fmt.Errorf("%s", usage)
	}
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(result)
}
