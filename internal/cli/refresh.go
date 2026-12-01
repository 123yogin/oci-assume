package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/123yogin/oci-assume/internal/ensure"
	"github.com/123yogin/oci-assume/internal/ocicli"
	"github.com/123yogin/oci-assume/internal/ociconfig"
	"github.com/123yogin/oci-assume/internal/shell"
	"github.com/123yogin/oci-assume/internal/state"
	"github.com/123yogin/oci-assume/internal/token"
)

const notifyEvery = 24 * time.Hour

// sessionWarn is how close to the hard session end a warning starts; above the 30m schedule so one run lands in it.
const sessionWarn = 45 * time.Minute

// schedulerEnv are the variables the Windows task may pass with --env.
var schedulerEnv = map[string]bool{"OCI_ASSUME_OCI_BIN": true, "OCI_ASSUME_STATE_DIR": true, "OCI_CLI_CONFIG_FILE": true}

func applyEnv(kvs []string) error {
	for _, kv := range kvs {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || !schedulerEnv[k] {
			return cfgErrorf("invalid --env %q", kv)
		}
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	return nil
}

func newRefresh(d *deps, f *flags) *cobra.Command {
	var all, background bool
	var env []string
	cmd := &cobra.Command{
		Use:   "refresh [profile]",
		Short: "Refresh a session (default $OCI_CLI_PROFILE), or every recently used one with --all",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := applyEnv(env); err != nil {
				return err
			}
			threshold, loginTimeout, err := f.durations()
			if err != nil {
				return err
			}
			if background {
				threshold = ensure.BackgroundThreshold(threshold)
			}
			names, err := refreshTargets(d, all, args)
			if err != nil {
				return err
			}
			ps, err := loadProfiles()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			out := cmd.OutOrStdout()
			if background {
				out, d.stderr = &stampWriter{w: out, now: d.now}, &stampWriter{w: d.stderr, now: d.now}
			}
			lr := &lazyRunner{newRunner: d.newRunner}
			var errs []error
			for _, name := range names {
				var end time.Time
				p, err := findProfile(ps, name)
				if err == nil {
					var a ensure.Action
					a, err = ensure.Ensure(ctx, lr, p, ensure.Options{
						Interactive: !background && d.isTTY(), Threshold: threshold,
						LoginTimeout: loginTimeout, Now: d.now,
					})
					err = lr.surface(err)
					end = sessionEndOf(p, d.now())
					if err != nil && errors.Is(err, ocicli.ErrNeedsLogin) && !end.IsZero() && !d.now().Before(end) {
						err = fmt.Errorf("session reached its maximum length at %s: %w", clock(end, d.now()), err)
					}
					if err == nil {
						fmt.Fprintf(out, "%s: %s\n", name, okText(a))
						if endingSoon(end, d.now()) {
							fmt.Fprintf(d.stderr, "oci-assume: %s\n", endWarning(name, end, d.now()))
						}
					}
				}
				if err != nil {
					printErr(d.stderr, fmt.Errorf("%s: %w", name, err))
					errs = append(errs, err)
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if serr := recordResult(ctx, d, name, err, background, end); serr != nil {
					fmt.Fprintf(d.stderr, "oci-assume: warning: could not record state: %v\n", serr)
				}
			}
			if len(errs) > 0 {
				return reported{errors.Join(errs...)}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "refresh every profile assumed in the last 24h")
	cmd.Flags().BoolVar(&background, "background", false, "never open a browser; notify instead")
	cmd.Flags().StringArrayVar(&env, "env", nil, "set KEY=VALUE before running (used by the Windows task)")
	_ = cmd.Flags().MarkHidden("env")
	return cmd
}

func refreshTargets(d *deps, all bool, args []string) ([]string, error) {
	switch {
	case all && len(args) > 0:
		return nil, errors.New("give a profile or --all, not both")
	case all:
		s, err := state.Load()
		if err != nil {
			return nil, err
		}
		return s.Recent(d.now(), 24*time.Hour), nil
	case len(args) == 1:
		return args, nil
	}
	if p := os.Getenv("OCI_CLI_PROFILE"); p != "" {
		return []string{p}, nil
	}
	return nil, cfgErrorf("no profile given and OCI_CLI_PROFILE is unset; run: oci-assume refresh <profile>")
}

func okText(a ensure.Action) string {
	if a == ensure.ActionNone {
		return "ok"
	}
	return string(a)
}

// recordResult writes LastResult; in background mode it notifies a needed login at most once per 24h,
// and a coming session end once per session. Notify runs outside the state lock, then is stamped.
func recordResult(ctx context.Context, d *deps, name string, err error, background bool, end time.Time) error {
	now := d.now()
	var body string
	if serr := updateState(ctx, func(s *state.State) {
		prev := s.LastResult[name]
		r := state.Result{At: now, OK: err == nil, Notified: prev.Notified, EndWarned: prev.EndWarned, Background: background}
		if err != nil {
			r.Msg = err.Error()
		}
		switch {
		case !background:
		case errors.Is(err, ocicli.ErrNeedsLogin) && now.Sub(r.Notified) >= notifyEvery:
			body = fmt.Sprintf("%s: session expired; run: oci-assume login %s", name, name)
		case err == nil && endingSoon(end, now) && !r.EndWarned.Equal(end):
			body = endWarning(name, end, now)
		}
		s.LastResult[name] = r
	}); serr != nil || body == "" {
		return serr
	}
	if nerr := d.notifier.Notify("oci-assume", body); nerr != nil {
		fmt.Fprintf(d.stderr, "oci-assume: warning: notify: %v\n", nerr)
		return nil
	}
	return updateState(ctx, func(s *state.State) {
		r := s.LastResult[name]
		if err == nil {
			r.EndWarned = end
		} else {
			r.Notified = now
		}
		s.LastResult[name] = r
	})
}

// sessionEndOf is p's hard session end from its token, or zero when unknown.
func sessionEndOf(p ociconfig.Profile, now time.Time) time.Time {
	if !p.IsSession() {
		return time.Time{}
	}
	info, err := token.Read(p.SecurityTokenFile, now)
	if err != nil {
		return time.Time{}
	}
	return info.SessionEnd
}

func endingSoon(end, now time.Time) bool {
	left := end.Sub(now)
	return !end.IsZero() && left > 0 && left <= sessionWarn
}

func endWarning(name string, end, now time.Time) string {
	return fmt.Sprintf("%s: session ends at %s (in %s) and cannot be refreshed past that; run: oci-assume login %s",
		name, clock(end, now), shell.FormatRemaining(end.Sub(now)), name)
}

// clock is t in local time, with the date only when it is not today.
func clock(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if y, m, dd := t.Date(); y == now.Year() && m == now.Month() && dd == now.Day() {
		return t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}

// stampWriter prefixes each line with the local time, for the background log.
type stampWriter struct {
	w   io.Writer
	now func() time.Time
	mid bool
}

func (s *stampWriter) Write(b []byte) (int, error) {
	var buf bytes.Buffer
	for _, line := range bytes.SplitAfter(b, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		if !s.mid {
			buf.WriteString(s.now().Format("2006-01-02 15:04:05 "))
		}
		buf.Write(line)
		s.mid = line[len(line)-1] != '\n'
	}
	if _, err := s.w.Write(buf.Bytes()); err != nil {
		return 0, err
	}
	return len(b), nil
}
