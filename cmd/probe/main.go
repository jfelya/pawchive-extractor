// Command probe is a developer diagnostic: it prints a post, its files and
// what each candidate URL answers. Not shipped in the UI.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/resolve"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Println("usage: probe <service> <user> <postID>")
		os.Exit(1)
	}
	service, user, id := os.Args[1], os.Args[2], os.Args[3]

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c := pawchive.New()
	p, err := c.Post(ctx, service, user, id)
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
	fmt.Printf("%s | %s | has_full=%v preview=%s\n", p.ID, p.Title, p.HasFull, p.PreviewState)

	hc := &http.Client{Timeout: 30 * time.Second}
	for i, f := range p.Files() {
		fmt.Printf("\n[%d] %s\n", i+1, f.Name)
		for _, cand := range resolve.Candidates(f) {
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, cand.URL, nil)
			req.Header.Set("Range", "bytes=0-0")
			resp, err := hc.Do(req)
			if err != nil {
				fmt.Printf("   %-8s ERR %v\n", cand.Source, err)
				continue
			}
			resp.Body.Close()
			fmt.Printf("   %-8s %d %s (%s)\n", cand.Source, resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Range"))
		}
	}
}
