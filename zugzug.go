// Copyright (c) 2023, Scott W. Dunlop
// All rights reserved.
//
// This source code is licensed under the BSD-style license found in the
// LICENSE file in the root directory of this source tree.

// Package zugzug makes it easy to bind a set of Zug tasks as subcommands of a command line program.
package zugzug

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"text/tabwriter"

	"github.com/swdunlop/zugzug-go/zug"
	"github.com/swdunlop/zugzug-go/zug/console"
	"github.com/swdunlop/zugzug-go/zug/parser"
	"github.com/swdunlop/zugzug-go/zug/worker"
)

// Main will assemble a configuration of tasks that can be performed with the provided options, and then run them based
// on the command line arguments.
func Main(options ...Option) {
	err := runMain(options...)
	if err == nil {
		return
	}

	var exit Exit
	if errors.As(err, &exit) {
		os.Exit(int(exit))
	}
	_, _ = fmt.Fprintln(os.Stderr, `!!`, err.Error())
	os.Exit(1)
}

func runMain(options ...Option) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	cfg, err := New(options...)
	if err != nil {
		return err
	}
	return cfg.Run(ctx, os.Args[1:]...)
}

// New will assemble a configuration of tasks that can be run based on context.
func New(options ...Option) (Interface, error) {
	cfg := &config{
		tasks:       make([]boundTask, 0, 32),
		defaultTask: `help`,
	}
	cfg.bindTask(helpTask{cfg}, cfg, nil, ``)
	for _, option := range options {
		option.apply(cfg)
		if cfg.err != nil {
			return nil, cfg.err
		}
	}
	cfg.tasks[0].with = append([]contextHook{}, cfg.with...)
	if len(cfg.parserHooks) > 0 {
		applied := make(map[any]bool, len(cfg.tasks))
		for i := range cfg.tasks {
			task := &cfg.tasks[i]
			if task.parser == nil {
				task.parser = parser.New() // shim in a parser.
			}
			if reflect.TypeOf(task.parser).Comparable() {
				if applied[task.parser] {
					continue
				}
				applied[task.parser] = true
			}
			for _, hook := range cfg.parserHooks {
				hook(task.parser)
			}
		}
	}
	return cfg, nil
}

// Default specifies the default task if no arguments are provided.
func Default(taskName string) Option {
	return fnOption(func(cfg *config) { cfg.defaultTask = taskName })
}

// Task describes a single command entry in Tasks.
type Task struct {
	Name     string                      // if empty, the name of the function will be used
	Fn       func(context.Context) error // the task function
	Use      string                      // if non-empty, explains what the task does
	Parser   Parser                      // if non-nil this will be used to parse additional arguments and flags
	Settings Settings                    // will be configured using the console environment
}

// Tasks specify a set of tasks that can be run by a Zugzug configuration and can be provided as an option to New and
// Main.
type Tasks []Task

func (seq Tasks) apply(cfg *config) {
	for _, it := range seq {
		name := strings.TrimSpace(it.Name)
		if it.Fn == nil {
			cfg.err = fmt.Errorf(`task %q has nil function`, name)
			return
		}
		pc := reflect.ValueOf(it.Fn).Pointer()
		if name == `` {
			if fn := runtime.FuncForPC(pc); fn != nil {
				name = fn.Name()
			}
			name = strings.TrimSuffix(name, `-fm`) // common for methods converted to functions
			name = sanitize(name)
		}
		if name == `` {
			cfg.err = fmt.Errorf(`all zugzug tasks must have a name`)
			return
		}
		id := uint(len(cfg.tasks) + 1)
		cfg.bindTask(workerTask{id: id, name: name, fn: it.Fn}, it.Parser, it.Settings, it.Use)
	}
}

// Helper describes an interface that may be implemented by a parser or task to explain its arguments and flags.  This
// is implemented by zug/parser.  This should return text like "foo bar [-f foo] file1 fileN...\nFLAGS:\n  -f
// .."
//
// Zugzug will prefer the parser's help to the task.
type Helper interface {
	// Help will return a string explaining the arguments and flags for the named command.
	Help(name string) string
}

type Parser = parser.Interface

// CommandName overrides the base command name used in help output.  An empty string suppresses the command name prefix
// entirely, which is useful for REPL-style interfaces.
func CommandName(name string) Option {
	return fnOption(func(cfg *config) { cfg.commandName = &name })
}

type config struct {
	with        []contextHook
	postWith    []contextHook
	parserHooks []parserHook
	beforeParse []func()
	tasks       []boundTask
	err         error
	defaultTask string
	commandName *string
}

func (cfg *config) Parse(ctx context.Context, _ string, args []string) (context.Context, error) {
	if len(args) == 0 {
		return ctx, nil
	}
	switch args[0] {
	case `--help`, `-h`:
		return ctx, nil
	}
	return context.WithValue(ctx, ctxHelpTopic{}, strings.Join(args, ` `)), nil
}

type ctxHelpTopic struct{}

func (cfg *config) Run(ctx context.Context, args ...string) error {
	if len(args) == 0 {
		if def := strings.TrimSpace(cfg.defaultTask); def != `` {
			args = rxSpace.Split(def, -1)
		}
	} else {
		switch args[0] {
		case `--help`, `-h`:
			args = append([]string{`help`}, args[1:]...)
		}
	}

	type job struct {
		ctx  context.Context
		task zug.Task
	}
	var jobs []job

	for len(args) > 0 {
		// TODO: support for using "--" to separate arguments from the command and its flags.
		task := cfg.match(args...)
		if task == nil {
			return fmt.Errorf(`unknown command %q; try "help" for a list of commands`, strings.Join(args, ` `))
		}
		args = args[len(task.name):]
		taskCtx := ctx
		for _, with := range task.with {
			taskCtx = with(taskCtx)
		}
		var parseName string
		var parseArgs []string
		if task.parser != nil {
			for _, reset := range cfg.beforeParse {
				reset()
			}
			parseName = cfg.baseCommandName()
			taskName := strings.Join(task.name, ` `)
			if parseName == `` {
				parseName = taskName
			} else {
				parseName += ` ` + taskName
			}
			parseArgs = args
			parsedCtx, err := task.parser.Parse(taskCtx, parseName, parseArgs)
			if err != nil {
				return err
			}
			if parsedCtx == nil {
				return cfg.explainTopic(taskCtx, taskName)
			}
			taskCtx = parsedCtx
			args = nil // we assume the parser has consumed all arguments
		}
		for _, with := range cfg.postWith {
			taskCtx = with(taskCtx)
		}
		if len(args) > 0 {
			switch args[0] {
			case `--help`, `-h`:
				// stop planning work, give the user help.
				return cfg.explainTopic(taskCtx, strings.Join(task.name, ` `))
			}
		}
		if task.settings != nil {
			err := task.settings.Apply(envLookup(taskCtx))
			if err != nil {
				return fmt.Errorf(`%w in %q`, err, strings.Join(task.name, ` `))
			}
			// Re-apply explicit CLI flags on top of environment settings so CLI flags win over env vars.
			if len(parseArgs) > 0 {
				if op, ok := task.parser.(overlayParser); ok {
					parsedCtx, err := op.ParseOverlay(taskCtx, parseName, parseArgs)
					if err != nil {
						return err
					}
					if parsedCtx != nil {
						taskCtx = parsedCtx
					}
				}
			}
		}
		jobs = append(jobs, job{ctx: taskCtx, task: task.task})
	}

	for _, job := range jobs {
		err := zug.Run(job.ctx, job.task)
		if err != nil {
			return err
		}
	}

	return nil
}

func (cfg *config) provideHelp(ctx context.Context) error {
	if topic, ok := ctx.Value(ctxHelpTopic{}).(string); ok {
		return cfg.explainTopic(ctx, topic)
	}

	argv0 := cfg.baseCommandName()
	tw := tabwriter.NewWriter(console.From(ctx).Stderr(), 0, 0, 2, ' ', 0)
	defer func() { _ = tw.Flush() }()
	_, _ = fmt.Fprintln(tw, `COMMANDS:`)
	for i := range cfg.tasks {
		task := &cfg.tasks[i]
		topic := strings.Join(task.name, ` `)
		if topic == `` || topic == `help` {
			continue
		}
		usage := task.use
		if ix := strings.IndexByte(usage, '\n'); ix > 0 {
			usage = usage[:ix]
		}
		usage = strings.TrimSuffix(usage, "\r")
		if argv0 == `` {
			_, _ = fmt.Fprintf(tw, "  %s \t%s\n", topic, usage)
		} else {
			_, _ = fmt.Fprintf(tw, "  %s %s \t%s\n", argv0, topic, usage)
		}
	}

	hasSettings := false
	for _, task := range cfg.tasks {
		if len(task.settings) > 0 {
			hasSettings = true
			break
		}
	}
	if !hasSettings {
		return nil
	}

	_, _ = fmt.Fprintln(tw, "\nSETTINGS:")
	explained := make(map[string]struct{}, len(cfg.tasks))
	for _, task := range cfg.tasks {
		for _, it := range task.settings {
			if _, ok := explained[it.Name]; ok {
				continue
			}
			explained[it.Name] = struct{}{}
			_, _ = fmt.Fprintln(tw, settingExplanation(it.Name, it.Use, get(it.Var)))
		}
	}
	return nil
}

func (cfg *config) explainTopic(ctx context.Context, topic string) error {
	task := cfg.matchExact(topic)
	if task == nil {
		return fmt.Errorf(`no help available for %q`, topic)
	}
	argv0 := cfg.baseCommandName()
	helpName := argv0 + ` ` + topic
	if argv0 == `` {
		helpName = topic
	}
	if helper, ok := task.parser.(Helper); ok {
		_ = console.PrintError(ctx, helper.Help(helpName))
	} else if helper, ok := task.task.(Helper); ok {
		_ = console.PrintError(ctx, helper.Help(helpName))
	} else {
		_ = console.PrintError(ctx, `COMMAND:`, helpName)
	}
	if task.use != `` {
		_ = console.PrintError(ctx, task.use)
	}

	if len(task.settings) > 0 {
		tw := tabwriter.NewWriter(console.From(ctx).Stderr(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, `SETTINGS:`)
		for _, it := range task.settings {
			_, _ = fmt.Fprintln(tw, settingExplanation(it.Name, it.Use, get(it.Var)))
		}
		_ = tw.Flush()
	}

	return nil
}

func settingExplanation(name, use, value string) string {
	if value == `` {
		return fmt.Sprintf("  %s \t%s", name, use)
	} else {
		return fmt.Sprintf("  %s \t%s (default: %q)", name, use, value)
	}
}

func (cfg *config) baseCommandName() string {
	if cfg.commandName != nil {
		return *cfg.commandName
	}
	argv0 := os.Args[0]
	argv0 = strings.TrimSuffix(argv0, `.exe`)
	if ix := strings.LastIndexByte(argv0, filepath.Separator); ix >= 0 {
		argv0 = argv0[ix+1:]
	}
	return argv0
}

func (cfg *config) bindTask(task zug.NamedTask, parser Parser, settings Settings, use string) {
	nameStr := strings.TrimSpace(task.TaskName())
	var nameSeq []string
	if nameStr != `` {
		nameSeq = rxSpace.Split(nameStr, -1)
	}

	cfg.tasks = append(cfg.tasks, boundTask{
		with:     append([]contextHook{}, cfg.with...),
		name:     nameSeq,
		task:     task,
		parser:   parser,
		settings: settings,
		use:      use,
	})
}

var rxSpace = regexp.MustCompile(`\s+`)

// matchExact returns the named task whose full command name equals topic, or nil if none match.
func (cfg *config) matchExact(topic string) *boundTask {
	words := rxSpace.Split(strings.TrimSpace(topic), -1)
	for i := range cfg.tasks {
		task := &cfg.tasks[i]
		if len(task.name) == len(words) && task.matches(words...) {
			return task
		}
	}
	return nil
}

// match returns the longest-prefix named task that matches the provided arguments, or nil if none match.
// Ties are broken by registration order.
func (cfg *config) match(args ...string) *boundTask {
	var best *boundTask
	for i := range cfg.tasks {
		task := &cfg.tasks[i]
		if task.matches(args...) && (best == nil || len(task.name) > len(best.name)) {
			best = task
		}
	}
	return best
}

type boundTask struct {
	with     []contextHook
	name     []string
	task     zug.NamedTask
	use      string
	parser   Parser
	settings Settings
}

// matches returns true if the args[:len(task.name)] matches task.name.
func (t *boundTask) matches(args ...string) bool {
	if len(args) < len(t.name) {
		return false
	}
	for i, name := range t.name {
		if name != args[i] {
			return false
		}
	}
	return true
}

// Interface describes the interface produced by New for running a task using a list of arguments.
type Interface interface {
	// Run will select a task based on the provided arguments.  If that task specifies a parser, its parser will be
	// provided with any remaining arguments.  Otherwise, Run will use the next argument to select another task, and
	// so on.
	Run(ctx context.Context, args ...string) error
}

// Console specifies console options.
func Console(options ...console.Option) Option {
	return fnOption(func(cfg *config) {
		cfg.with = append(cfg.with, func(ctx context.Context) context.Context {
			return console.With(ctx, options...)
		})
	})
}

// Verbosity specifies control of console verbosity for tasks whose parsers support parser.BoolFlagger.  This adds flags for
// "-v / --verbose", "-q / --quiet", and "-s / --silent".
func Verbosity() Option {
	return fnOption(func(cfg *config) {
		var (
			quiet   = false
			verbose = false
			silent  = false
		)
		cfg.beforeParse = append(cfg.beforeParse, func() {
			quiet = false
			verbose = false
			silent = false
		})
		cfg.parserHooks = append(cfg.parserHooks, func(fs parser.Interface) {
			bf, ok := fs.(parser.BoolFlagger)
			if !ok {
				return
			}
			bf.BoolFlag(&verbose, `verbose`, `v`, `logs commands and their stderr to stderr`)
			bf.BoolFlag(&quiet, `quiet`, `q`, `only logs commands and their stderr to stderr if they fail`)
			bf.BoolFlag(&silent, `silent`, `s`, `suppresses command logging entirely`)
		})
		cfg.postWith = append(cfg.postWith, func(ctx context.Context) context.Context {
			switch {
			case verbose:
				ctx = console.With(ctx, console.Verbose())
			case quiet:
				ctx = console.With(ctx, console.Quiet())
			case silent:
				ctx = console.With(ctx, console.Silent())
			}
			return ctx
		})
	})
}

type fnOption func(*config)

func (fn fnOption) apply(cfg *config) { fn(cfg) }

type Option interface {
	apply(*config)
}

func sanitize(name string) string {
	// TODO: normalize whitespace.
	ix := strings.LastIndexByte(name, '.')
	if ix >= 0 {
		name = name[ix+1:]
	}
	name = rxFirstCap.ReplaceAllString(name, "${1}-${2}")
	name = rxAllCap.ReplaceAllString(name, "${1}-${2}")
	name = strings.Join(rxWord.FindAllString(name, -1), `-`)
	return strings.ToLower(name)
}

var (
	rxFirstCap = regexp.MustCompile(`(.)([\p{Lu}][\p{Ll}]+)`)
	rxAllCap   = regexp.MustCompile(`([\p{Ll}0-9])([\p{Lu}])`)
	rxWord     = regexp.MustCompile(`[\pL0-9]+`)
)

// Exit, when returned as an error by a task to Main, causes it to exit with a specific error code but not print
// any error.
type Exit int

func (ex Exit) Error() string { return fmt.Sprint(`exit code `, int(ex)) }

type parserHook func(parser.Interface)

type overlayParser interface {
	ParseOverlay(ctx context.Context, name string, arguments []string) (context.Context, error)
}

type contextHook func(context.Context) context.Context

type helpTask struct{ cfg *config }

func (t helpTask) RunTask(ctx context.Context) error { return t.cfg.provideHelp(ctx) }
func (t helpTask) TaskName() string                  { return `help` }

type workerTask struct {
	id   uint
	name string
	fn   func(context.Context) error
}

func (t workerTask) RunTask(ctx context.Context) error {
	return worker.Run(ctx, t.id, t.fn)
}

func (t workerTask) TaskName() string { return t.name }
