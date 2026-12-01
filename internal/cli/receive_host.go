package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/central"
)

// HostTokenJSON is the output of `receive host add|rotate --json`: the
// token is shown this once.
type HostTokenJSON struct {
	Host      string `json:"host"`
	Token     string `json:"token,omitempty"`
	TokenFile string `json:"token_file,omitempty"`
	HostsFile string `json:"hosts_file"`
}

// HostListJSON is the output of `receive host list --json`.
type HostListJSON struct {
	HostsFile string              `json:"hosts_file"`
	Hosts     []central.HostEntry `json:"hosts"`
}

func hostErr(err error) error {
	switch {
	case errors.Is(err, central.ErrHostUnknown):
		return errKind(ErrKindNotFound, err)
	case errors.Is(err, central.ErrHostExists):
		return errKind(ErrKindConflict, err)
	case errors.Is(err, central.ErrInvalidHost):
		return usage(err)
	}
	return err
}

// writeTokenFile writes a new token to path with mode 0600; an existing
// file is never replaced.
func writeTokenFile(path, tok string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, tok); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (e *env) receiveHostCmd(hostsFile *string) *cobra.Command {
	c := &cobra.Command{
		Use:   "host",
		Short: "Manage the hosts that may deliver to this receiver (experimental)",
		Long: `Manage the hosts file of the receiver: one line per host with the
SHA-256 of its token. add and rotate create a random token and show it
once (or write it to --token-file, mode 0600); the receiver keeps only the
hash. rm revokes a host; what it delivered stays in the archive. A running
receiver picks up every change with the next request.

Experimental: set TOTAL_RECALL_EXPERIMENTAL=sync.`,
		Args: usageArgs(cobra.NoArgs),
	}
	token := func(use, short string, do func(path, host string) (string, error)) *cobra.Command {
		var of outputFlags
		var tokenFile string
		cmd := &cobra.Command{Use: use + " HOST", Short: short, Args: usageArgs(cobra.ExactArgs(1))}
		cmd.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
			if err := e.requireSync(); err != nil {
				return err
			}
			if tokenFile != "" {
				if _, err := os.Lstat(tokenFile); err == nil {
					return usagef("--token-file %s exists; it is never replaced", tokenFile)
				}
			}
			path := e.hostsPath(*hostsFile)
			tok, err := do(path, args[0])
			if err != nil {
				return hostErr(err)
			}
			out := HostTokenJSON{Host: args[0], HostsFile: path}
			if tokenFile != "" {
				if err := writeTokenFile(tokenFile, tok); err != nil {
					return fmt.Errorf("token file: %w (the hosts file is changed already: run rotate %s)", err, args[0])
				}
				out.TokenFile = tokenFile
			} else {
				out.Token = tok
			}
			if o.format.IsJSON() {
				return o.object(out)
			}
			if out.TokenFile != "" {
				_, err = fmt.Fprintf(o.w, "%s: token written to %s (mode 0600); copy it to the host as its [central] token_file\n", out.Host, out.TokenFile)
				return err
			}
			_, err = fmt.Fprintf(o.w, "%s: %s\nThe token is shown this once. Put it on the host in the file of [central] token_file (mode 0600).\n", out.Host, out.Token)
			return err
		})
		of.register(cmd)
		cmd.Flags().StringVar(&tokenFile, "token-file", "", "write the token to this new file (mode 0600) instead of showing it")
		return cmd
	}
	rm := &cobra.Command{Use: "rm HOST", Short: "Revoke a host: its token stops working", Args: usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := e.requireSync(); err != nil {
				return err
			}
			if err := central.RemoveHost(e.hostsPath(*hostsFile), args[0]); err != nil {
				return hostErr(err)
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s: removed; its sessions stay in the archive\n", args[0])
			return err
		}}
	var of outputFlags
	list := &cobra.Command{Use: "list", Short: "List the hosts with the hash of their token", Args: usageArgs(cobra.NoArgs)}
	list.RunE = e.readRun(&of, func(_ *cobra.Command, _ []string, o *output) error {
		if err := e.requireSync(); err != nil {
			return err
		}
		path := e.hostsPath(*hostsFile)
		hs, err := central.ListHosts(path)
		if err != nil {
			return errKind(ErrKindConfig, err)
		}
		out := HostListJSON{HostsFile: path, Hosts: hs}
		if out.Hosts == nil {
			out.Hosts = []central.HostEntry{}
		}
		if o.format.IsJSON() {
			return o.object(out)
		}
		rows := make([][]string, 0, len(hs))
		for _, h := range hs {
			rows = append(rows, []string{h.Host, h.Hash[:12] + "…"})
		}
		return o.table([]string{"HOST", "TOKEN SHA-256"}, rows)
	})
	of.register(list)
	c.AddCommand(
		token("add", "Add a host with a new token", central.AddHost),
		token("rotate", "Give a host a new token; the old one stops working", central.RotateHost),
		rm, list)
	return c
}
