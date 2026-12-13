// melt turns a binary EU5 save into a zip-compressed text save that the
// converter reads without rakaly.dll. Useful when Windows blocks the DLL
// (Smart App Control): melt the save on another machine, then convert the result.
//
//	melt -dll rakaly.dll input.eu5 output.eu5
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"os"

	"eu5tovic3/eu5"
)

func main() {
	dll := flag.String("dll", "rakaly.dll", "path to rakaly.dll")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: melt [-dll rakaly.dll] input.eu5 output.eu5")
		os.Exit(2)
	}
	text, err := eu5.ReadSaveText(flag.Arg(0), *dll, func(f string, a ...any) { fmt.Printf(f+"\n", a...) })
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
	out, err := os.Create(flag.Arg(1))
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
	zw := zip.NewWriter(out)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "gamestate", Method: zip.Deflate})
	w.Write(text)
	if err := zw.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
	out.Close()
	fmt.Printf("Wrote %s (%d MB text).\n", flag.Arg(1), len(text)>>20)
}
