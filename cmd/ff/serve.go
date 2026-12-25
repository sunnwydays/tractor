package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"

	"ffl/internal/server"
	"ffl/web"
)

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", 8377, "port on this computer")
	open := fs.Bool("open", false, "open the browser")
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
	return http.Serve(ln, server.New(web.Files))
}
