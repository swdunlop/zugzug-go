// Copyright (c) 2023, Scott W. Dunlop
// All rights reserved.
//
// This source code is licensed under the BSD-style license found in the
// LICENSE file in the root directory of this source tree.

package main

import (
	"context"
	"fmt"
	"time"

	zugzug "github.com/swdunlop/zugzug-go"
	"github.com/swdunlop/zugzug-go/zug"
	"github.com/swdunlop/zugzug-go/zug/console"
	"github.com/swdunlop/zugzug-go/zug/parser"
)

var (
	port             = `8080`
	requestTimeLimit = time.Second
	sleepTime        = time.Second
)

func main() {
	// Main will take over the program, running tasks based on the command line arguments.
	zugzug.Main(
		zugzug.Verbosity(),
		zugzug.Tasks{
			{Fn: Check, Use: `runs all checks in parallel`},
			{Fn: CheckSpelling, Use: `checks spelling`},
			{Fn: CheckLinks, Use: `checks links`},
			{Fn: GenerateHTML, Use: `generates HTML`},
			// Multi-word aliases for the same Go function.
			{Fn: ListGoSources, Use: `finds Go source files`},
			{Name: `list go-sources`, Fn: ListGoSources, Use: `finds Go source files`},
			{Name: `list go sources`, Fn: ListGoSources, Use: `finds Go source files`},
			{
				Fn:  Sleep,
				Use: `sleeps for a specified duration`,
				Parser: parser.New(
					parser.Duration(&sleepTime, `duration`, `t`, `how long to sleep`),
					parser.Example(`example sleep -t 250ms`, `sleep for 250 milliseconds`),
				),
			},
			{
				Name: `serve`,
				Fn:   ServeSite,
				Use:  `serves the site`,
				Parser: parser.New(
					parser.String(&port, `port`, `p`, `the port to serve on (overrides PORT)`),
					parser.Duration(&requestTimeLimit, `timeout`, `t`, `request time limit (overrides REQUEST_TIME_LIMIT)`),
					parser.Arg(`dir`, `directory to serve`, false),
					parser.Example(`PORT=9090 example serve ./public`, `serve ./public on port 9090`),
				),
				Settings: zugzug.Settings{
					{Var: &port, Name: `PORT`, Use: `the port to serve on`},
					{Var: &requestTimeLimit, Name: `REQUEST_TIME_LIMIT`, Use: `the time limit for requests`},
				},
			},
			{Name: `ql`, Fn: RunQL, Use: `runs the QL command line utility`, Parser: parser.Custom()},
		},
	)
}

func ServeSite(ctx context.Context) error {
	return console.Printf(ctx, "serving on port %s (timeout %s, args %v)\n", port, requestTimeLimit, parser.Args(ctx))
}

func Check(ctx context.Context) error {
	return zug.Start(ctx,
		CheckSpelling,
		CheckLinks,
	)
}

func GenerateHTML(ctx context.Context) error {
	return console.Print(ctx, `generating HTML`)
}

func CheckSpelling(ctx context.Context) error {
	return console.Print(ctx, `checking spelling`)
}

func CheckLinks(ctx context.Context) error {
	return console.Print(ctx, `checking links`)
}

func ListGoSources(ctx context.Context) error {
	return console.Run(ctx, `find`, `.`, `-name`, `*.go`)
}

func RunQL(ctx context.Context) error {
	args := append([]string{`run`, `github.com/cznic/ql/ql@latest`}, parser.Args(ctx)...)
	return console.Run(ctx, `go`, args...)
}

func Sleep(ctx context.Context) error {
	c2, cancel := context.WithTimeout(ctx, sleepTime)
	defer cancel()
	<-c2.Done()
	if ctx.Err() != nil {
		return fmt.Errorf(`sleep interrupted`)
	}
	return nil
}
