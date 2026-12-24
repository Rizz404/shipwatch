package sync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/Rizz404/shipwatch/internal/release"
	"github.com/Rizz404/shipwatch/internal/store"
)

type statusFile struct {
	SchemaVersion int       `json:"schema_version"`
	GeneratedAt   time.Time `json:"generated_at"`
	Targets       []struct {
		Repository  string     `json:"repository"`
		Environment string     `json:"environment"`
		SourceSHA   string     `json:"source_sha"`
		Sequence    int        `json:"sequence"`
		Pending     bool       `json:"pending"`
		Running     bool       `json:"running"`
		StartedAt   *time.Time `json:"started_at"`
	} `json:"targets"`
}

// readStatus returns messages that are safe to show: they name no path.
func readStatus(path string, now time.Time) (statusFile, error) {
	var st statusFile
	if path == "" {
		return st, errors.New("no server status file is configured")
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, errors.New("server status file is missing")
	}
	if err != nil {
		return st, errors.New("server status file cannot be read")
	}
	defer f.Close()
	if err := json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&st); err != nil {
		return st, errors.New("server status file is not valid")
	}
	if st.SchemaVersion != 1 {
		return st, fmt.Errorf("server status file has unknown schema_version %d", st.SchemaVersion)
	}
	if st.GeneratedAt.IsZero() || st.GeneratedAt.After(now.Add(time.Minute)) {
		return st, errors.New("server status file has no usable generated_at")
	}
	return st, nil
}

// Status loads the server status file. A target that is absent keeps its last value and ages.
func (s *Syncer) Status() error {
	st, readErr := readStatus(s.StatusFile, s.Now())
	for _, t := range s.Targets {
		if t.Kind != release.Server {
			continue
		}
		err := s.Store.Update(t.Name, func(r *store.Repo) {
			r.Kind = t.Kind
			if readErr != nil {
				r.StatusError = readErr.Error()
				return
			}
			r.StatusError = ""
			found := map[string]bool{}
			for _, x := range st.Targets {
				if !strings.EqualFold(x.Repository, Account+"/"+t.Name) {
					continue
				}
				v := store.Target{Version: release.Version{SHA: x.SourceSHA, Seen: st.GeneratedAt},
					Sequence: x.Sequence, Pending: x.Pending, Running: x.Running}
				if x.StartedAt != nil {
					v.Started = *x.StartedAt
				}
				switch x.Environment {
				case "production":
					r.Production = v
				case "staging":
					r.Staging = v
				default:
					continue
				}
				found[x.Environment] = true
			}
			if !found["production"] || !found["staging"] {
				r.StatusError = "server status file does not list this application completely"
			}
		})
		if err != nil {
			return err
		}
	}
	return readErr
}
