package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"

	"insightscope/go-backend/internal/analysis"
)

func TestTextEmbeddingV4Batches(t *testing.T) {
	for _, failSecond := range []bool{false, true} {
		t.Run(strconv.FormatBool(failSecond), func(t *testing.T) {
			inputs := make([]string, 101)
			for i := range inputs {
				inputs[i] = strconv.Itoa(i)
			}
			offset := 0
			server := Server{HTTPClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				var payload struct{ Input []string }
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if want := min(10, len(inputs)-offset); len(payload.Input) != want {
					t.Fatalf("batch at %d: got %d inputs, want %d", offset, len(payload.Input), want)
				}
				if failSecond && offset == 10 {
					return &http.Response{StatusCode: 429, Body: io.NopCloser(bytes.NewReader(nil))}, nil
				}
				rows := make([]map[string]any, 0, len(payload.Input))
				for i := len(payload.Input) - 1; i >= 0; i-- {
					n, _ := strconv.Atoi(payload.Input[i])
					rows = append(rows, map[string]any{"index": i, "embedding": []float64{1, float64(n)}})
				}
				offset += len(payload.Input)
				body, _ := json.Marshal(map[string]any{"data": rows})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
			})}}
			cfg := analysis.AIConfig{BaseURL: "https://maas-api.antdigital.com/v1", Model: textEmbeddingV4Model}
			vectors, err := server.wikiEmbeddings(context.Background(), cfg, inputs)
			if failSecond {
				if err == nil || vectors != nil || offset != 10 {
					t.Fatal("failed batch returned partial vectors or continued the request")
				}
				return
			}
			if err != nil || len(vectors) != len(inputs) || offset != len(inputs) {
				t.Fatalf("incomplete embedding request: %d vectors, %v", len(vectors), err)
			}
			for i, vector := range vectors {
				ratio := vector[1] / vector[0]
				if ratio < float64(i)-1e-9 || ratio > float64(i)+1e-9 {
					t.Fatalf("vector %d is out of order: %v", i, vector)
				}
			}
		})
	}
}
