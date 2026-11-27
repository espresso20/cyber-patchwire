package tui

import "os"

// userHome is a variable so tests never depend on the real home folder.
var userHome = os.UserHomeDir
