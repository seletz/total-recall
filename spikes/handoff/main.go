// Command handoff is a PROTOTYPE for the spike "hand a project over to
// another harness" (#579). It is not part of the product: no command of
// total-recall calls it, and its output may change or go away. It answers
// what an overview of a project looks like when it is made from the archive
// alone, without a model, and how large it gets:
//
//	mise run demo:db
//	go run ./spikes/handoff -db build/demo.db -project wetterwarte
//
// The archive is opened read-only and the document goes to stdout.
// docs/explanation/uebergabe.md has the proposal that came out of it.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/seletz/total-recall/internal/store"
)

func main() {
	var o Options
	db := flag.String("db", "build/demo.db", "archive to read (never opened for writing)")
	tz := flag.String("tz", "Europe/Berlin", "time zone of the dates")
	flag.StringVar(&o.Project, "project", "", "project: name, path or remote URL")
	flag.StringVar(&o.Tenant, "tenant", "", "only the sessions of this tenant")
	flag.IntVar(&o.MaxBytes, "max-bytes", 16<<10, "upper limit of the document")
	flag.IntVar(&o.Sessions, "sessions", 10, "how many of the latest sessions to list")
	flag.BoolVar(&o.IncludeUser, "include-user", false, "include memory files of type user")
	flag.Parse()
	if err := run(*db, *tz, o); err != nil {
		fmt.Fprintln(os.Stderr, "handoff:", err)
		os.Exit(1)
	}
}

func run(db, tz string, o Options) error {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return err
	}
	o.Location = loc
	st, err := store.OpenReadOnly(db)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	out, err := Build(context.Background(), st, o)
	if err != nil {
		return err
	}
	_, err = os.Stdout.WriteString(out)
	return err
}
