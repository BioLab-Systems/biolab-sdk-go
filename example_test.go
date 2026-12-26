package biolabrun_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	biolabrun "github.com/BioLab-Systems/biolab-sdk-go"
)

// No Output line: these examples compile with the tests but would need a live
// key to run.

func Example() {
	client, err := biolabrun.NewClient() // reads BIOLAB_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	page, err := client.ListWorkspaces(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	for _, ws := range page.Data {
		fmt.Println(ws.ID, ws.Name)
	}
	for run, err := range client.ListRunsAll(ctx, "ws_1", "prj_1", nil) {
		if err != nil {
			var apiErr *biolabrun.APIError
			if errors.As(err, &apiErr) {
				log.Fatalf("%s (request %s)", apiErr.Code, apiErr.RequestID)
			}
			log.Fatal(err)
		}
		fmt.Println(run.Ref, run.State)
	}
}

func ExampleVerifyWebhook() {
	http.HandleFunc("/hook", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "unreadable body", http.StatusBadRequest)
			return
		}
		ev, err := biolabrun.VerifyWebhook(os.Getenv("BIOLAB_WEBHOOK_SECRET"), r.Header, body)
		if err != nil {
			http.Error(w, "bad signature", http.StatusBadRequest)
			return
		}
		fmt.Println(ev.Type, ev.ID)
	})
}

func ExampleClient_DownloadToFile() {
	client, err := biolabrun.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	file := biolabrun.FileParams{Area: biolabrun.AreaResult, Path: "out/sample.vcf.gz"}
	if _, err := client.DownloadToFile(context.Background(), "ws_1", "prj_1", file, "sample.vcf.gz"); err != nil {
		log.Fatal(err)
	}
}
