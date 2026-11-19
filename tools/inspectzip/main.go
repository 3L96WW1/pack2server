package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	zr, err := zip.OpenReader(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		fmt.Printf("%8d %s\n", f.UncompressedSize64, f.Name)
		if len(os.Args) > 2 && strings.Contains(f.Name, os.Args[2]) {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			fmt.Println(string(b))
		}
	}
}
