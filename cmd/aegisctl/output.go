package main

import (
	"io"
	"os"
)

func outputWriter() io.Writer { return os.Stdout }
