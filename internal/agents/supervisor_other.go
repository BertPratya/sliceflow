//go:build !linux

package agents

import (
	"os"
	"os/exec"
)

// supervisorCommand returns the command that runs sliceflow's own
// program with args.
//
// Not yet detached on this system: the supervisor stays in the
// terminal's session, so closing the terminal may end it. Owed, see
// docs/other-systems.md. The error says why the program's path could
// not be found.
func supervisorCommand(args ...string) (*exec.Cmd, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.Command(path, args...), nil
}

// SendOutputTo does nothing on this system yet, and returns nil: the
// output stays where it is. Owed, see docs/other-systems.md.
func SendOutputTo(path string) error {
	return nil
}
