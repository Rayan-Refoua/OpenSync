package accelerator

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallRequiresCompleteVerifiedBundle(t *testing.T) {
	for _, tc := range []struct {
		name, replacement string
		wrongHash         bool
	}{
		{name: "valid"},
		{name: "tampered", wrongHash: true},
		{name: "unexpected member", replacement: "../escape.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			z := zip.NewWriter(&body)
			for i, name := range members {
				if i == 0 && tc.replacement != "" {
					name = tc.replacement
				}
				f, err := z.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.Write([]byte(name)); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			hash := fmt.Sprintf("%x", sha256.Sum256(body.Bytes()))
			if tc.wrongHash {
				hash = "invalid"
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Write(body.Bytes())
			}))
			defer server.Close()
			root := t.TempDir()
			path := filepath.Join(root, version)
			err := install(context.Background(), path, bundle{url: server.URL, sha256: hash, size: int64(body.Len())})
			if tc.name == "valid" {
				if err != nil || !installed(path, hash) {
					t.Fatalf("verified archive was not installed: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("unverified archive installed")
			}
			files, err := os.ReadDir(root)
			if err != nil || len(files) != 0 {
				t.Fatalf("failed install left files: %v %v", files, err)
			}
		})
	}
}

func TestReviewScoresCompetingOffsets(t *testing.T) {
	query := make([][128]float32, 8)
	ref := make([][128]float32, 80)
	for i := range query {
		query[i][i] = 1
		ref[i+10][i] = 1
		ref[i+40][i] = .9
	}
	row := ReviewRow{SavedOffset: 10}
	if err := score(context.Background(), ref, query, &row); err != nil {
		t.Fatal(err)
	}
	if row.BestOffset == nil || *row.BestOffset != 10 || row.SavedScore == nil || *row.SavedScore != 1 ||
		row.RivalOffset == nil || *row.RivalOffset != 40 || row.RivalScore == nil || *row.RivalScore < .89 {
		t.Fatalf("unexpected review ranking: %+v", row)
	}
}
