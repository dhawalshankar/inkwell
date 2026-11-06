package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"inkwell/internal/store"
)

func aliasCommand(st *store.Store, cfg config, args []string) error {
	ctx := context.Background()
	usage := errors.New("usage: alias add <alias> <canonical> [note…] | alias rm <alias> | alias list")
	if len(args) == 0 {
		return usage
	}
	switch {
	case args[0] == "add" && len(args) >= 3:
		return st.AddAlias(ctx, args[1], args[2], strings.Join(args[3:], " "))
	case args[0] == "rm" && len(args) == 2:
		return st.RemoveAlias(ctx, args[1])
	case args[0] == "list" && len(args) == 1:
		list, err := st.AliasList(ctx)
		if err != nil {
			return err
		}
		for _, a := range list {
			line := a.Alias + " → " + a.Slug
			if a.Note != nil {
				line += "  # " + *a.Note
			}
			fmt.Fprintln(cfg.stdout(), line)
		}
		return nil
	}
	return usage
}
