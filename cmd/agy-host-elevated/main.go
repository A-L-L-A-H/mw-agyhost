package main

import (
	"fmt"

	"github.com/A-L-L-A-H/mw-agyhost/internal/buildinfo"
)

func main() {
	fmt.Println("agy-host elevated broker (phase 0 scaffold)", buildinfo.String())
}
