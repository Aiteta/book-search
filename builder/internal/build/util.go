package build

import "os"

func renameDB(from, to string) error { return os.Rename(from, to) }
