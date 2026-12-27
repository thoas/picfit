package main

import (
	"context"
	"fmt"
	"os"

	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/server"
	"github.com/thoas/picfit/signature"
	"github.com/urfave/cli/v3"
)

func main() {
	app := &cli.Command{
		Name: "picfit",
		Version: fmt.Sprintf("%s [git:%s:%s]\ncompiled using %s at %s", constants.Version,
			constants.Branch, constants.Revision, constants.Compiler, constants.BuildTime),
		Authors: []any{"thoas <florent.messa@gmail.com>"},
		Usage:   "Display, manipulate, transform and cache your images",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "config",
				Aliases: []string{"c"},
				Usage:   "Config file path",
				Sources: cli.EnvVars("PICFIT_CONFIG_PATH"),
			},
		},
	}

	app.Commands = []*cli.Command{
		{
			Name:    "version",
			Aliases: []string{"v"},
			Usage:   "Retrieve the version number",
			Action: func(_ context.Context, _ *cli.Command) error {
				fmt.Printf("picfit %s\n", constants.Version)
				return nil
			},
		},
		{
			Name:    "signature",
			Aliases: []string{"s"},
			Usage:   "Verify that your client application is generating correct signatures",
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:  "key",
					Usage: "The signing key",
				},
				&cli.StringFlag{
					Name:  "algorithm",
					Value: string(signature.SHA1),
					Usage: "The signature algorithm: sha1 or sha256",
				},
			},
			Action: func(_ context.Context, c *cli.Command) error {
				key := c.String("key")
				if key == "" {
					fmt.Fprintf(os.Stderr, "You must provide a key\n")
					os.Exit(1)
				}

				if c.Args().Len() < 1 {
					fmt.Fprintf(os.Stderr, "You must provide a Query String\n")
					os.Exit(1)
				}

				queryString := c.Args().First()

				algorithms, err := signature.ParseAlgorithms([]string{c.String("algorithm")})
				if err != nil {
					fmt.Fprintln(os.Stderr, err.Error())
					os.Exit(1)
				}
				algorithm := algorithms[0]

				sig, err := signature.SignRawWith(algorithm, key, queryString)

				if err != nil {
					fmt.Println(err.Error())
					os.Exit(1)
				}

				// the server verifies the signature of the sorted query string
				appended := signature.AppendSig(queryString, sig)

				fmt.Fprintf(os.Stdout, "Query String: %s\n", queryString)
				fmt.Fprintf(os.Stdout, "Signature: %s\n", sig)
				fmt.Fprintf(os.Stdout, "Signed Query String: %s\n", appended)
				return nil
			},
		},
	}
	app.Action = func(ctx context.Context, c *cli.Command) error {
		config := c.String("config")

		// Without a config file, the settings come from the environment
		// variables alone (PICFIT_*).
		if config != "" {
			if _, err := os.Stat(config); err != nil {
				fmt.Fprintf(os.Stderr, "Can't find config file `%s`\n", config)
				os.Exit(1)
			}
		}

		if err := server.Run(ctx, config); err != nil {
			fmt.Fprint(os.Stderr, err)
			os.Exit(1)
		}
		return nil
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
