package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"falcon-panel/internal/service"
)

func logHint() string { return filepath.Join(service.DataDir, "falcon.log") }

// asRoot is for Linux: Windows asks by itself.
func asRoot(command string) string { return command }

const canElevate = true // Windows can ask for more rights later on

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

func indonesian() bool {
	id, _, _ := kernel32.NewProc("GetUserDefaultUILanguage").Call()
	return id&0x3ff == 0x21
}

// doubleClicked says whether Falcon was started from Explorer: then the
// console window is its own, while in a terminal it is shared with the shell.
func doubleClicked() bool {
	var ids [2]uint32
	n, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	return n == 1
}

// wizard is what people see who double-click the program.
func wizard() {
	err := install(options{})
	if errors.Is(err, errElsewhere) {
		return
	}
	if err != nil {
		fmt.Println(err)
	}
	fmt.Print("\n" + say("enter"))
	fmt.Scanln()
}

// elevate starts Falcon again as administrator if it is not one yet. It
// reports true when the other one takes over.
func elevate(o options, cmd string) (bool, error) {
	if service.Elevated() {
		return false, nil
	}
	self, err := os.Executable()
	if err != nil {
		return false, err
	}
	if console.real() {
		fmt.Println("  " + say("rights"))
	}
	args := []string{cmd, "--pause", "--chosen"}
	if o.yes {
		args = append(args, "--yes")
	}
	if o.purge {
		args = append(args, "--delete-data")
	}
	if o.join != "" {
		args = append(args, "--join", windows.EscapeArg(o.join))
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(self)
	if err != nil {
		return false, err
	}
	line, err := windows.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return false, err
	}
	if err := windows.ShellExecute(0, verb, file, line, nil, windows.SW_SHOWNORMAL); err != nil {
		return false, fmt.Errorf("%s (%w)", say("cancelled"), err)
	}
	return true, nil
}

// showsColours turns on the drawing codes, which older consoles lack.
func showsColours() bool {
	out := windows.Handle(os.Stdout.Fd())
	var mode uint32
	return windows.GetConsoleMode(out, &mode) == nil && windows.SetConsoleMode(out, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}

// openBrowser goes through Explorer, so the browser runs with the person's
// normal rights and not as administrator.
func openBrowser(url string) { exec.Command("explorer.exe", url).Start() }
