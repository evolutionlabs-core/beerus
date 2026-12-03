package main

import (
	"fmt"
	"net/url"

	"github.com/evolutionlabs-core/beerus/internal/bank"
	"github.com/evolutionlabs-core/beerus/internal/bank/server"
	"github.com/evolutionlabs-core/beerus/internal/setup"
)

func cmdBusiness(args []string) error {
	if len(args) == 0 {
		return usageError("business")
	}
	f := newFlags("business", true)
	switch args[0] {
	case "add":
		name := f.fs.String("name", "", "business `name`, shown on name enquiry")
		if _, err := f.parse("business add", args, 1); err != nil {
			return err
		}
		if *name == "" {
			return fmt.Errorf("--name is required; %w", usageError("business add"))
		}
		id, c, err := f.dial()
		if err != nil {
			return err
		}
		out, err := c.do("POST", bankPath(id, "businesses"), map[string]string{"name": *name})
		if err != nil {
			return err
		}
		return f.show(out, func() error {
			bz, err := decodeMap[server.AddedBusiness](out)
			if err != nil {
				return err
			}
			fmt.Printf("Added %s, %s, at %s. Pool account %s.\n\n", bz.ID, bz.Name, id, bz.PoolNUBAN)
			return printBusinessKey(id, bz.Key)
		})
	case "list":
		limit := f.fs.String("limit", "", "page size, a `number` from 1 to 1000")
		cursor := f.fs.String("cursor", "", "the next_cursor from the last page")
		if _, err := f.parse("business list", args, 1); err != nil {
			return err
		}
		id, c, err := f.dial()
		if err != nil {
			return err
		}
		out, err := c.do("GET", bankPath(id, "businesses")+listQuery(*limit, *cursor, url.Values{}), nil)
		if err != nil {
			return err
		}
		return f.show(out, func() error { return printBusinesses(out) })
	case "rekey":
		pos, err := f.parse("business rekey", args, 2)
		if err != nil {
			return err
		}
		id, c, err := f.dial()
		if err != nil {
			return err
		}
		out, err := c.do("POST", bankPath(id, "businesses", pos[1], "rekey"), nil)
		if err != nil {
			return err
		}
		return f.show(out, func() error {
			fmt.Printf("Issued a new key for %s. The old key no longer works.\n\n", pos[1])
			return printBusinessKey(id, fmt.Sprint(out["key"]))
		})
	case "remove":
		pos, err := f.parse("business remove", args, 2)
		if err != nil {
			return err
		}
		id, c, err := f.dial()
		if err != nil {
			return err
		}
		out, err := c.do("POST", bankPath(id, "businesses", pos[1], "remove"), nil)
		if err != nil {
			return err
		}
		return f.show(out, func() error {
			fmt.Printf("Removed %s at %s. Its key no longer works.\n", pos[1], id)
			return nil
		})
	}
	return usageError("business")
}

func printBusinessKey(bankID, key string) error {
	c, err := setup.LoadConfig(defaultDir())
	if err != nil {
		return err
	}
	b := c.Bank(bankID)
	if b == nil {
		return fmt.Errorf("bank %s is not in the setup", bankID)
	}
	w := newTable()
	fmt.Fprintf(w, "Key\t%s\t(shown once)\n", key)
	fmt.Fprintf(w, "Business API\t%s/business/v1\n", b.APIURL())
	return w.Flush()
}

func printBusinesses(out map[string]any) error {
	rows, err := decodeList[bank.Business](out)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Println("No businesses. Add one with beerus business add.")
		return nil
	}
	w := newTable()
	fmt.Fprintln(w, "ID\tNAME\tPOOL ACCOUNT\tSTATUS")
	for _, r := range rows {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.ID, r.Name, r.PoolNUBAN, r.Status)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("print businesses: %w", err)
	}
	fmt.Println(plural(len(rows), "business", "businesses") + " on this page.")
	printNext(out)
	return nil
}
