package main

import (
	"fmt"
	"os"
	"time"

	"github.com/go-waitfor/waitfor-fs/v2"
	"github.com/go-waitfor/waitfor-http/v2"
	"github.com/go-waitfor/waitfor-mongodb/v2"
	"github.com/go-waitfor/waitfor-mysql/v2"
	"github.com/go-waitfor/waitfor-postgres/v2"
	"github.com/go-waitfor/waitfor-proc/v2"
	"github.com/go-waitfor/waitfor/v2"
	"github.com/urfave/cli/v2"
)

var version string

func main() {
	if err := newApp().Run(os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRunner() (*waitfor.Runner, error) {
	return waitfor.New(
		fs.Use(),
		proc.Use(),
		http.Use(),
		postgres.Use(),
		mongodb.Use(),
		mysql.Use(),
	)
}

func newApp() *cli.App {
	initial := &interval{5 * time.Second}
	maximum := &interval{time.Minute}

	return &cli.App{
		Name:      "waitfor",
		Usage:     "Wait for resources before running a command",
		UsageText: "waitfor [options] -r URL [-r URL ...] command [arguments...]",
		Version:   version,
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name:     "resource",
				Aliases:  []string{"r"},
				Usage:    "resource URL to wait for (repeat for multiple resources)",
				EnvVars:  []string{"WAITFOR_RESOURCE"},
				Required: true,
			},
			&cli.Uint64Flag{
				Name:    "attempts",
				Aliases: []string{"a"},
				Usage:   "maximum attempts per resource (0 for unlimited)",
				EnvVars: []string{"WAITFOR_ATTEMPTS"},
				Value:   5,
			},
			&cli.GenericFlag{
				Name:    "interval",
				Usage:   "initial retry interval in seconds or as a duration (e.g. 500ms)",
				EnvVars: []string{"WAITFOR_INTERVAL"},
				Value:   initial,
			},
			&cli.GenericFlag{
				Name:    "max-interval",
				Usage:   "maximum retry interval in seconds or as a duration (e.g. 1m)",
				EnvVars: []string{"WAITFOR_MAX_INTERVAL"},
				Value:   maximum,
			},
		},
		Action: func(ctx *cli.Context) error {
			args := ctx.Args().Slice()
			if len(args) == 0 {
				return cli.Exit("executable is required", 1)
			}

			runner, err := newRunner()
			if err != nil {
				return err
			}

			program := waitfor.Program{
				Executable: args[0],
				Args:       args[1:],
				Resources:  ctx.StringSlice("resource"),
			}

			return runner.RunTo(ctx.Context, program, ctx.App.Writer,
				waitfor.WithAttempts(ctx.Uint64("attempts")),
				waitfor.WithInterval(initial.Duration),
				waitfor.WithMaxInterval(maximum.Duration),
			)
		},
	}
}
