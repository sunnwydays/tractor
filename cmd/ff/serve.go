package main

import (
	"flag"
	"fmt"
	iofs "io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"

	"ffl/internal/server"
	"ffl/web"
)

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", 8377, "port on this computer")
	open := fs.Bool("open", false, "open the browser")
	files := fs.String("files", "", "folder to serve the pages from, to see edits at once (the web folder)")
	fs.Parse(args)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	url := "http://" + ln.Addr().String()
	fmt.Println("Finding Friends lab at", url)
	if *open {
		switch runtime.GOOS {
		case "windows":
			exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		case "darwin":
			exec.Command("open", url).Start()
		default:
			exec.Command("xdg-open", url).Start()
		}
	}
	var pages iofs.FS = web.Files
	if *files != "" {
		pages = os.DirFS(*files)
	}
	return http.Serve(ln, server.New(pages))
}
