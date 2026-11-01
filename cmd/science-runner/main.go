// science-runner performs a finite empirical process-checkpoint experiment.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"paro/internal/science"
)

func main() {
	if len(os.Args) == 5 && os.Args[1] == "worker" {
		if e := science.EmpiricalWorker(os.Args[2], os.Args[3], os.Args[4]); e != nil {
			fmt.Fprintln(os.Stderr, "worker failed")
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 1 && !(len(os.Args) == 3 && os.Args[1] == "measure") {
		fmt.Fprintln(os.Stderr, "usage: science-runner")
		os.Exit(2)
	}
	binary, e := os.Executable()
	if e != nil {
		os.Exit(1)
	}
	var out science.EmpiricalResult
	if len(os.Args) == 3 {
		out, e = science.RunEmpiricalIn(context.Background(), binary, os.Args[2])
	} else {
		out, e = science.RunEmpirical(context.Background(), binary)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(out)
}
