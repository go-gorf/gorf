package local

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/go-gorf/gorf"
	"golang.org/x/term"
)

// Manage runs one of the users app's commands, if args name one, and
// reports whether they did. A project calls it at the start of main, with
// its own arguments, so that its users can be managed from a terminal as
// Django's are with manage.py:
//
//	if done, err := users.Manage(ctx, os.Args[1:], os.Stdin, os.Stdout); done {
//		if err != nil {
//			log.Fatal(err)
//		}
//		return
//	}
//
// The commands:
//
//	createuser <email> [--staff] [--name <name>]
//	createsuperuser <email> [--name <name>]
//	changepassword <email>
//	creategroup <name> [permission ...]
//	addtogroup <email> <group>
//
// A password is never an argument, where the shell would keep it. At a
// terminal it is asked for twice without being shown; otherwise one line
// is read from in, so a script can pipe it.
func (a *App) Manage(ctx context.Context, args []string, in io.Reader, out io.Writer) (handled bool, err error) {
	if len(args) == 0 {
		return false, nil
	}
	switch args[0] {
	case "createuser":
		return true, a.createUserCommand(ctx, args[1:], in, out, false)
	case "createsuperuser":
		return true, a.createUserCommand(ctx, args[1:], in, out, true)
	case "changepassword":
		return true, a.changePasswordCommand(ctx, args[1:], in, out)
	case "creategroup":
		if len(args) < 2 {
			return true, errors.New("usage: creategroup <name> [permission ...]")
		}
		group, err := a.CreateGroup(ctx, args[1], args[2:]...)
		if err != nil {
			return true, err
		}
		fmt.Fprintf(out, "Created the group %s with %d permissions.\n", group.Name, len(group.Permissions))
		return true, nil
	case "addtogroup":
		if len(args) != 3 {
			return true, errors.New("usage: addtogroup <email> <group>")
		}
		if err := a.AddToGroup(ctx, args[1], args[2]); err != nil {
			if errors.Is(err, gorf.ErrNotFound) {
				return true, fmt.Errorf("there is no user %s, or no group %s", normalize(args[1]), args[2])
			}
			return true, err
		}
		fmt.Fprintf(out, "%s is in the group %s.\n", normalize(args[1]), args[2])
		return true, nil
	}
	return false, nil
}

// createUserCommand adds a user; with super, one who is staff and a
// superuser, as Django's createsuperuser does.
func (a *App) createUserCommand(ctx context.Context, args []string, in io.Reader, out io.Writer, super bool) error {
	command, usage := "createuser", "createuser <email> [--staff] [--name <name>]"
	if super {
		command, usage = "createsuperuser", "createsuperuser <email> [--name <name>]"
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	staff := &super
	if !super {
		staff = flags.Bool("staff", false, "may use the admin")
	}
	name := flags.String("name", "", "the user's name")
	email, err := emailAndFlags(flags, args)
	if err != nil {
		return fmt.Errorf("usage: %s: %w", usage, err)
	}
	// Said before a password is asked for, not after it was typed twice.
	if _, err := a.byEmail(ctx, email); err == nil {
		return fmt.Errorf("there is already a user %s", normalize(email))
	}
	password, err := readPassword(in, out)
	if err != nil {
		return err
	}
	user, err := a.CreateUser(ctx, email, password, *staff)
	if err != nil {
		return err
	}
	if *name != "" || super {
		user.Name, user.Superuser = *name, super
		if err := a.Repo.Update(ctx, user.ID(), user); err != nil {
			return err
		}
	}
	kind := "user"
	switch {
	case super:
		kind = "superuser"
	case *staff:
		kind = "staff user"
	}
	fmt.Fprintf(out, "Created the %s %s.\n", kind, user.Email)
	return nil
}

func (a *App) changePasswordCommand(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("changepassword", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	email, err := emailAndFlags(flags, args)
	if err != nil {
		return fmt.Errorf("usage: changepassword <email>: %w", err)
	}
	if _, err := a.byEmail(ctx, email); err != nil {
		return fmt.Errorf("there is no user %s", normalize(email))
	}
	password, err := readPassword(in, out)
	if err != nil {
		return err
	}
	if err := a.SetPassword(ctx, email, password); err != nil {
		return err
	}
	fmt.Fprintf(out, "Changed the password of %s.\n", normalize(email))
	return nil
}

// emailAndFlags reads a command's arguments: one email, with the flags
// before or after it.
func emailAndFlags(flags *flag.FlagSet, args []string) (string, error) {
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	rest := flags.Args()
	if len(rest) == 0 {
		return "", errors.New("an email is needed")
	}
	if err := flags.Parse(rest[1:]); err != nil {
		return "", err
	}
	if flags.NArg() > 0 {
		return "", fmt.Errorf("%q is one argument too many", flags.Arg(0))
	}
	return rest[0], nil
}

// readPassword asks for a password. At a terminal it is typed twice and
// not shown; from anything else, such as a pipe, one line is read.
func readPassword(in io.Reader, out io.Writer) (string, error) {
	if file, ok := in.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		fmt.Fprint(out, "Password: ")
		first, err := term.ReadPassword(int(file.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		fmt.Fprint(out, "Password again: ")
		second, err := term.ReadPassword(int(file.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		if string(first) != string(second) {
			return "", errors.New("the two passwords are not the same")
		}
		return string(first), nil
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		return "", errors.New("no password was given: type it at a terminal, or pipe one line in")
	}
	return strings.TrimRight(line, "\r\n"), nil
}
