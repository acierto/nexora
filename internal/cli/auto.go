package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/acierto/nexora/internal/links"
)

// runGroup handles the commands that have an action: workspace and hook.
func runGroup(ctx context.Context, args []string, cwd string, stdout, stderr io.Writer) int {
	fail := func(err error, code int) int { fmt.Fprintln(stderr, err); return code }
	command := args[0]
	usage := map[string]string{
		"workspace": "Usage: nexora workspace add|remove|list [--config <path>] [--json]\nRegisters the workspaces that automatic runs may link.\n",
		"hook":      "Usage: nexora hook install|remove [--json]\nManages the Git hook that links new clones and worktrees in registered workspaces.\n",
	}[command]
	if len(args) < 2 || args[1] == "--help" || args[1] == "-h" {
		if len(args) < 2 {
			return fail(errors.New(strings.TrimSpace(usage)), 2)
		}
		fmt.Fprint(stdout, usage)
		return 0
	}
	action := args[1]
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "")
	file := "./nexora.yaml"
	if command == "workspace" && action != "list" {
		flags.StringVar(&file, "config", file, "")
	}
	err := flags.Parse(args[2:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if err != nil || flags.NArg() != 0 {
		return fail(errors.New(strings.TrimSpace(usage)), 2)
	}
	registry, err := links.DefaultRegistry()
	if err != nil {
		return fail(err, 1)
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(cwd, file)
	}
	file = filepath.Clean(file)
	var output bytes.Buffer
	var value any
	switch command + " " + action {
	case "workspace add", "workspace remove":
		change, verb := registry.Add, "Registered"
		if action == "remove" {
			change, verb = registry.Remove, "Forgot"
		}
		if err := change(file); err != nil {
			return fail(err, 1)
		}
		value = map[string]string{"workspace": file}
		fmt.Fprintf(&output, "%s %s\n", verb, file)
	case "workspace list":
		files, err := registry.List()
		if err != nil {
			return fail(err, 1)
		}
		value = map[string]any{"workspaces": files}
		for _, f := range files {
			fmt.Fprintln(&output, f)
		}
		if len(files) == 0 {
			fmt.Fprintln(&output, "No workspace is registered.")
		}
	case "hook install", "hook remove":
		var report links.HookReport
		verb := "Installed for"
		if action == "install" {
			executable, err := os.Executable()
			if err != nil {
				return fail(err, 1)
			}
			report, err = links.InstallHook(ctx, registry, executable)
			if err != nil {
				return fail(err, 1)
			}
		} else {
			verb = "Removed from"
			if report, err = links.RemoveHook(ctx, registry); err != nil {
				return fail(err, 1)
			}
		}
		value = report
		for _, name := range report.Done {
			fmt.Fprintf(&output, "%s %s\n", verb, name)
		}
		for _, note := range report.Notes {
			fmt.Fprintln(&output, "Note: "+note)
		}
		if len(report.Done)+len(report.Notes) == 0 {
			fmt.Fprintln(&output, "Nothing to do.")
		}
	default:
		return fail(errors.New(strings.TrimSpace(usage)), 2)
	}
	if *asJSON {
		output.Reset()
		if err := encode(&output, value); err != nil {
			return fail(err, 1)
		}
	}
	if _, err := io.Copy(stdout, &output); err != nil {
		return fail(err, 1)
	}
	return 0
}

// runAuto links the current project if the user registered its workspace. It is
// started by hooks, so it is silent without news and never fails its caller.
func runAuto(ctx context.Context, cwd string, stdout, stderr io.Writer) int {
	registry, err := links.DefaultRegistry()
	var project *links.Project
	if err == nil {
		project, err = links.Auto(ctx, registry, cwd)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Nexora: shared links were not checked: %v\n", err)
		return 0
	}
	if project == nil || project.State == links.Excluded {
		return 0
	}
	if project.Error != "" {
		fmt.Fprintf(stdout, "Nexora: shared links in %s were not checked: %s\n", project.Name, project.Error)
		return 0
	}
	made, problems := 0, []string{}
	for _, l := range project.Links {
		switch l.Action {
		case links.Create, links.Replace, links.Refresh:
			made++
		case links.Conflict, links.Failed:
			problems = append(problems, l.Path)
		}
	}
	parts := []string{}
	if made > 0 {
		parts = append(parts, fmt.Sprintf("connected %d shared path%s; an agent that is already running loads new files in its next session", made, map[bool]string{false: "s"}[made == 1]))
	}
	if len(problems) > 0 {
		parts = append(parts, "could not connect "+strings.Join(problems, ", ")+" (run nexora status in the workspace folder)")
	}
	if len(parts) > 0 {
		fmt.Fprintf(stdout, "Nexora: in %s, %s\n", project.Name, strings.Join(parts, "; "))
	}
	return 0
}
