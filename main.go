// Shipwatch shows what runs in production and what blocks the next release. It only reads.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Rizz404/shipwatch/internal/github"
	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
	"github.com/Rizz404/shipwatch/internal/sync"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func open() (*store.Store, *sync.Syncer, error) {
	dir := env("SHIPWATCH_DATA_DIR", ".")
	st, err := store.Open(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("database: %w", err)
	}
	s := &sync.Syncer{Store: st, Targets: sync.Targets, StatusFile: os.Getenv("SHIPWATCH_STATUS_FILE"), Now: time.Now}
	if token := os.Getenv("SHIPWATCH_GITHUB_TOKEN"); token != "" {
		s.GitHub = github.New(token, st)
	}
	return st, s, nil
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	if sha == "" {
		return "-"
	}
	return sha
}

func status(ctx context.Context, out io.Writer) error {
	st, s, err := open()
	if err != nil {
		return err
	}
	defer st.Close()
	loadErr := s.All(ctx)

	repos, err := st.Repos(store.Owner)
	if err != nil {
		return err
	}
	now := time.Now()
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "REPOSITORY\tSTATE\tMAIN\tPRODUCTION\tBEHIND\tMAIN CI\tPULLS\tALERTS\tWORKFLOWS")
	for _, r := range repos {
		runs, err := st.Runs(store.Owner, r.Name, now.AddDate(0, 0, -90))
		if err != nil {
			return err
		}
		rules := store.Rules(runs)
		state := string(r.State(runs, now))
		if state == "" {
			state = "-"
		}
		live, behind := "-", "-"
		if r.Kind != release.Platform {
			live = short(r.Live().SHA)
			if r.Live().SHA != "" {
				behind = fmt.Sprint(r.BehindBy)
			}
		}
		alerts := fmt.Sprint(len(r.Alerts))
		if r.AlertsOff {
			alerts = "off"
		} else if r.AlertsAt.IsZero() {
			alerts = "?"
		}
		pins := make([]string, len(r.Pins))
		for i, p := range r.Pins {
			pins[i] = short(p)
		}
		ci := release.MainCI(rules, r.Main.SHA)
		if ci == "" {
			ci = "no run"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			r.Name, state, short(r.Main.SHA), live, behind, ci, len(r.Pulls), alerts, strings.Join(pins, ","))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	for _, r := range repos {
		for _, p := range r.Pulls {
			fmt.Fprintf(out, "  %s#%d %s\n", r.Name, p.Number, p.Status)
		}
		for _, msg := range []string{r.GitHubError, r.AlertsError, r.StatusError} {
			if msg != "" {
				fmt.Fprintf(out, "  %s: %s\n", r.Name, msg)
			}
		}
	}
	if s.GitHub != nil {
		requests, unchanged := s.GitHub.Stats()
		fmt.Fprintf(out, "requests: %d, unchanged (304): %d\n", requests, unchanged)
	}
	return loadErr
}

func main() {
	log.SetFlags(0)
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(context.Background())
	case "status":
		err = status(context.Background(), os.Stdout)
	case "hash":
		err = hashPassword()
	case "totp":
		printTOTP()
	default:
		log.Fatal("usage: shipwatch serve|status|hash|totp")
	}
	if err != nil {
		log.Fatal(err)
	}
}

// CI skip pilot: a code change next to a document must run everything.
