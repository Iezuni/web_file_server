package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const webRoot = "./dist"

func main() {

	enableLog := true
	for _, arg := range os.Args {
		// enable or disable log
		if arg == "-nolog" {
			enableLog = false
		}
	}

	if !enableLog {
		log.SetOutput(io.Discard)
	}

	// ensure web root exists
	if _, err := os.Stat(webRoot); os.IsNotExist(err) {
		log.Fatalf("web root %s does not exist", webRoot)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	addr := ln.Addr().String()
	url := "http://" + addr + "/"
	log.Printf("Server listening at %s", url)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Log method and path
		log.Printf("%s %s", r.Method, r.URL.Path)

		// Map URL path to filesystem, prevent traversal
		p := path.Clean(r.URL.Path)
		// prevent going above webRoot
		p = strings.TrimPrefix(p, "/")
		fsPath := filepath.Join(webRoot, filepath.FromSlash(p))

		fi, err := os.Stat(fsPath)
		if err != nil {
			if os.IsNotExist(err) {
				http.NotFound(w, r)
				return
			}
			log.Printf("stat error: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		if fi.IsDir() {
			// look for index.html
			index := filepath.Join(fsPath, "index.html")
			if _, err := os.Stat(index); err == nil {
				// serve index.html
				http.ServeFile(w, r, index)
				return
			}
			// No index.html -> return plain text listing
			f, err := os.Open(fsPath)
			if err != nil {
				log.Printf("open dir error: %v", err)
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			defer f.Close()
			files, err := f.ReadDir(-1)
			if err != nil {
				log.Printf("readdir error: %v", err)
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			fileNames := []string{}
			dirNames := []string{}
			for _, file := range files {

				if file.IsDir() {
					dirNames = append(dirNames, file.Name())
				} else {
					fileNames = append(fileNames, file.Name())

				}
			}
			sort.Strings(fileNames)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			// join with unix newlines as requested
			returnString := ""

			// add slash to directories
			for _, dir := range dirNames {
				returnString += dir + "/\n"
			}
			returnString += strings.Join(fileNames, "\n")

			fmt.Fprint(w, returnString)
			return

		}

		// regular file -> serve
		http.ServeFile(w, r, fsPath)
	})

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- http.Serve(ln, handler)
	}()

	// open browser (best-effort)
	if err := openBrowser(url); err != nil {
		log.Printf("failed to open browser: %v", err)
	} else {
		log.Printf("opened browser to %s", url)
	}

	// block until server exits (or error)
	if err := <-serverErr; err != nil {
		log.Fatalf("server error: %v", err)
	}

	log.Printf("server stopped, press any key to exit...")
	var b [1]byte
	os.Stdin.Read(b[:])

}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default: // linux, freebsd, etc.
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
