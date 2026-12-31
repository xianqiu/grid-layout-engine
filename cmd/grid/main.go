// Command grid returns grid layouts for graphs.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/layout"
	"grid-layout-engine/internal/protocol"
)

// Release builds set this from the tag with -ldflags "-X main.version=...".
var version = "dev"

// The CLI can exit on cancellation even if stdin is waiting for more bytes.
func readCLIRequest(ctx context.Context, in io.Reader) (protocol.Request, error) {
	type decoded struct {
		request protocol.Request
		err     error
	}
	done := make(chan decoded, 1)
	go func() {
		req, err := protocol.Read(in)
		done <- decoded{req, err}
	}()
	select {
	case result := <-done:
		return result.request, result.err
	case <-ctx.Done():
		return protocol.Request{}, ctx.Err()
	}
}

func run(ctx context.Context, args []string, in io.Reader, out, diagnostics io.Writer) int {
	if slices.Equal(args, []string{"--version"}) {
		if _, err := fmt.Fprintln(out, "grid", version); err != nil {
			return 1
		}
		return 0
	}

	fail := func(code string, err error) int {
		_ = json.NewEncoder(diagnostics).Encode(struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{code, diagnosticMessage(err)})
		return 1
	}
	var rows int
	if len(args) == 3 && args[0] == "layout" && args[1] == "--rows" {
		n, err := strconv.Atoi(args[2])
		if err != nil || n < 1 {
			return fail("invalid_input", errors.New("--rows requires a positive integer"))
		}
		rows = n
	} else if !slices.Equal(args, []string{"layout"}) {
		return fail("invalid_input", errors.New("usage: grid layout [--rows N]"))
	}
	failInput := func(err error) int {
		return fail(layoutErrorCode(err, "invalid_input"), err)
	}
	if err := ctx.Err(); err != nil {
		return failInput(err)
	}
	req, err := readCLIRequest(ctx, in)
	if canceled := ctx.Err(); canceled != nil {
		return failInput(canceled)
	}
	if err != nil {
		return failInput(err)
	}
	job, err := req.Prepare()
	if err != nil {
		return failInput(err)
	}
	if rows > 0 {
		job.Input.Rows = rows
	}
	output, err := layout.Solve(ctx, job)
	if err != nil {
		return fail(layoutErrorCode(err, "internal_error"), err)
	}
	if err := ctx.Err(); err != nil {
		return fail(layoutErrorCode(err, "internal_error"), err)
	}
	if err := protocol.Write(out, output); err != nil {
		return fail("internal_error", err)
	}
	return 0
}

// Search attempts can report the same cause via errors.Join.
func diagnosticMessage(err error) string {
	lines := strings.Split(err.Error(), "\n")
	seen := make(map[string]bool)
	unique := lines[:0]
	for _, line := range lines {
		if !seen[line] {
			unique = append(unique, line)
			seen[line] = true
		}
	}
	return strings.Join(unique, "\n")
}

func layoutErrorCode(err error, fallback string) string {
	switch {
	case errors.Is(err, grid.ErrInputLimit):
		return "input_limit_exceeded"
	case errors.Is(err, grid.ErrResourceLimit):
		return "resource_limit_exceeded"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, grid.ErrNoLayoutFound):
		return "layout_not_found"
	case errors.Is(err, grid.ErrInvalidInput):
		return "invalid_input"
	default:
		return fallback
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
