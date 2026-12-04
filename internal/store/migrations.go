package store

import "os"

func mkDir(path string) error { return os.MkdirAll(path, 0o700) }
