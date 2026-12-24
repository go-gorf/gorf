package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime/debug"

	"github.com/go-gorf/gorf/internal/scaffold"
	"github.com/spf13/cobra"
)

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "gorf",
		Short:         "Start and run gorf projects",
		Version:       version(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newInit(), newApp(), newRun(), newCreateUser(), newCreateSuperuser(), newChangePassword(), newCreateGroup(), newAddToGroup())
	return root
}

// version is the module version this tool was installed at.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

func newInit() *cobra.Command {
	var module, store string
	var noTidy bool
	cmd := &cobra.Command{
		Use:   "startproject <name>",
		Short: "Write a new project into a directory of that name",
		Example: `  gorf startproject shop
  gorf startproject shop --module github.com/acme/shop
  gorf startproject shop --store dynamodb`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kept, err := scaffold.ParseStore(store)
			if err != nil {
				return err
			}
			root, err := scaffold.Project(".", args[0], module, kept)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Wrote the project %s.\n", root)
			if !noTidy {
				fmt.Fprintln(out, "Fetching what it needs (go mod tidy)...")
				if err := goCommand(cmd, root, "mod", "tidy"); err != nil {
					return fmt.Errorf("the project is written, but go mod tidy failed in it: %w", err)
				}
			}
			if kept == scaffold.DynamoDB {
				fmt.Fprintf(out, "\nIt keeps its data in DynamoDB. To run it against DynamoDB Local:\n\n  cd %s\n  DYNAMODB_ENDPOINT=http://localhost:8000 gorf runserver\n\nIts README says how to start DynamoDB Local and how to run it on AWS.\nThen open http://localhost:8080/docs\n", root)
				return nil
			}
			fmt.Fprintf(out, "\nTo run it:\n\n  cd %s\n  gorf runserver\n\nThen open http://localhost:8080/docs\n", root)
			return nil
		},
	}
	cmd.Flags().StringVar(&module, "module", "", "the project's Go module path (default: its name)")
	cmd.Flags().StringVar(&store, "store", "gorm", "where the project keeps its data: gorm (a SQL database) or dynamodb")
	cmd.Flags().BoolVar(&noTidy, "no-tidy", false, "do not run go mod tidy in the new project")
	return cmd
}

func newApp() *cobra.Command {
	var model, store string
	cmd := &cobra.Command{
		Use:   "startapp <name>",
		Short: "Write a new app into a directory of that name",
		Long: `Write a new app into a directory of that name, inside the current one.
Run it from the project's apps directory.`,
		Example: `  cd apps && gorf startapp orders
  gorf startapp blog_posts --model Post
  gorf startapp orders --store dynamodb`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kept, err := scaffold.ParseStore(store)
			if err != nil {
				return err
			}
			root, err := scaffold.App(".", args[0], model, kept)
			if err != nil {
				return err
			}
			made := args[0] + ".New(db)"
			if kept == scaffold.DynamoDB {
				made = args[0] + ".New(client, table), with a table of its own,"
			}
			fmt.Fprintf(cmd.OutOrStdout(),
				"Wrote the app %s.\nIn project.go, import it, make it with %s add it to the apps in newProject and register its Repo with the admin.\n", root, made)
			return nil
		},
	}
	cmd.Flags().StringVar(&model, "model", "", `the name of the app's model (default: made from the app's name, "notes" gives Note)`)
	cmd.Flags().StringVar(&store, "store", "gorm", "where the app keeps its data: gorm or dynamodb, as the project does")
	return cmd
}

func newRun() *cobra.Command {
	return &cobra.Command{
		Use:   "runserver [-- arguments for the project]",
		Short: "Run the project in the current directory (go run .)",
		Long: `Run the project in the current directory, as go run . does. Where it
listens is the project's own setting: a project from startproject reads
ADDR, such as ADDR=localhost:9000.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return goCommand(cmd, ".", append([]string{"run", "."}, args...)...)
		},
	}
}

// A project's users are in its own database, which only the project
// knows how to open. So these two hand over to the project itself, as
// `go run . createuser ...`, and the project's users app does the work.

func newCreateUser() *cobra.Command {
	return &cobra.Command{
		Use:   "createuser <email> [--staff] [--name <name>]",
		Short: "Add a user to the project in the current directory",
		Long: `Add a user to the project in the current directory. The password is
asked for and not shown; a script can pipe it in as one line. With
--staff the user may use the admin.`,
		Example: `  gorf createuser maria@example.com
  gorf createuser admin@example.com --staff --name "Site admin"`,
		DisableFlagParsing: true,
		RunE:               projectCommand("createuser"),
	}
}

func newCreateSuperuser() *cobra.Command {
	return &cobra.Command{
		Use:   "createsuperuser <email> [--name <name>]",
		Short: "Add a superuser to the project in the current directory",
		Long: `Add a superuser to the project in the current directory: a staff user
who is allowed everything. The password is asked for and not shown.`,
		Example:            `  gorf createsuperuser admin@example.com`,
		DisableFlagParsing: true,
		RunE:               projectCommand("createsuperuser"),
	}
}

func newChangePassword() *cobra.Command {
	return &cobra.Command{
		Use:                "changepassword <email>",
		Short:              "Give a user of the project in the current directory a new password",
		Example:            `  gorf changepassword maria@example.com`,
		DisableFlagParsing: true,
		RunE:               projectCommand("changepassword"),
	}
}

func newCreateGroup() *cobra.Command {
	return &cobra.Command{
		Use:                "creategroup <name> [permission ...]",
		Short:              "Add a group, with permissions, to the project in the current directory",
		Example:            `  gorf creategroup editors view_note add_note change_note`,
		DisableFlagParsing: true,
		RunE:               projectCommand("creategroup"),
	}
}

func newAddToGroup() *cobra.Command {
	return &cobra.Command{
		Use:                "addtogroup <email> <group>",
		Short:              "Put a user of the project in the current directory in a group",
		Example:            `  gorf addtogroup maria@example.com editors`,
		DisableFlagParsing: true,
		RunE:               projectCommand("addtogroup"),
	}
}

// projectCommand runs one of the project's own commands with the
// arguments as they were given.
func projectCommand(name string) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		for _, arg := range args {
			if arg == "-h" || arg == "--help" {
				return cmd.Help()
			}
		}
		return goCommand(cmd, ".", append([]string{"run", ".", name}, args...)...)
	}
}

// goCommand runs the go tool in dir, showing what it prints as it prints it.
func goCommand(cmd *cobra.Command, dir string, args ...string) error {
	c := exec.CommandContext(cmd.Context(), "go", args...)
	c.Dir = dir
	c.Stdin = os.Stdin
	c.Stdout = cmd.OutOrStdout()
	c.Stderr = cmd.ErrOrStderr()
	return c.Run()
}
