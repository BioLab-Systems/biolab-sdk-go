// Package biolabrun is the Go SDK for the BioLab.run public API: workspaces,
// projects, samples, project files, uploads, pipeline runs, events and
// webhooks.
//
// Make a client with an API key (blr_…), or let it read BIOLAB_API_KEY. Every
// method takes a context first. List methods return one page; the matching
// …All method is an iterator over every item:
//
//	client, err := biolabrun.NewClient(biolabrun.WithAPIKey("blr_…"))
//	if err != nil {
//		log.Fatal(err)
//	}
//	ctx := context.Background()
//
//	page, err := client.ListWorkspaces(ctx, nil)
//	if err != nil {
//		log.Fatal(err)
//	}
//	for _, ws := range page.Data {
//		fmt.Println(ws.ID, ws.Name)
//	}
//
//	for run, err := range client.ListRunsAll(ctx, "ws_1", "prj_1", nil) {
//		if err != nil {
//			log.Fatal(err)
//		}
//		fmt.Println(run.Ref, run.State)
//	}
//
// An answer other than 2xx is an *APIError with the API's code and request id;
// no answer at all is a *ConnectionError:
//
//	_, err = client.GetWorkspace(ctx, "ws_missing")
//	var apiErr *biolabrun.APIError
//	if errors.As(err, &apiErr) && apiErr.Code == "not_found" {
//		fmt.Println("no such workspace, request", apiErr.RequestID)
//	}
//
// Answers 429, 500, 502, 503 and 504 are retried up to three times for GET,
// PUT and DELETE, for the operations the API documents as safe to repeat
// (RegisterSample and the three upload calls), and for any POST or PATCH sent
// with a context from WithIdempotencyKey.
//
// A webhook receiver checks each request with VerifyWebhook:
//
//	http.HandleFunc("/hook", func(w http.ResponseWriter, r *http.Request) {
//		body, _ := io.ReadAll(r.Body)
//		ev, err := biolabrun.VerifyWebhook(os.Getenv("BIOLAB_WEBHOOK_SECRET"), r.Header, body)
//		if err != nil {
//			http.Error(w, "bad signature", http.StatusBadRequest)
//			return
//		}
//		fmt.Println(ev.Type, ev.ID)
//	})
package biolabrun
