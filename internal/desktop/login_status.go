package desktop

import "os"

// LoginStatus says whether the application starts at login, in the words the
// install script prints. It needs no running instance.
func LoginStatus() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return startupState(executable).String(), nil
}
