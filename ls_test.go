package gsutil

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

func TestLsSimple(t *testing.T) {
	client := newMockClient()
	client.store["my-bucket"] = map[string][]byte{
		"a/bar.txt":   []byte("bar"),
		"a/b/foo.txt": []byte("foo"),
	}

	// Capture stdout
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err := Ls(context.Background(), client, []string{"gs://my-bucket/a/"}, false, false, false, false, false, "")
	w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	expected := "gs://my-bucket/a/b/\ngs://my-bucket/a/bar.txt\n"
	if output != expected {
		t.Errorf("expected %q, got %q", expected, output)
	}
}

func TestLsRecursive(t *testing.T) {
	client := newMockClient()
	client.store["my-bucket"] = map[string][]byte{
		"a/bar.txt":   []byte("bar"),
		"a/b/foo.txt": []byte("foo"),
	}

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err := Ls(context.Background(), client, []string{"gs://my-bucket/a/"}, true, false, false, false, false, "")
	w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	expected := "gs://my-bucket/a/:\ngs://my-bucket/a/bar.txt\n\ngs://my-bucket/a/b/:\ngs://my-bucket/a/b/foo.txt\n"
	if output != expected {
		t.Errorf("expected %q, got %q", expected, output)
	}
}

func TestLsLongRecursive(t *testing.T) {
	client := newMockClient()
	client.store["my-bucket"] = map[string][]byte{
		"a/bar.txt":   []byte("bar"), // size 3
		"a/b/foo.txt": []byte("foo"), // size 3
	}

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err := Ls(context.Background(), client, []string{"gs://my-bucket/a/"}, true, true, false, false, false, "")
	w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	if !strings.Contains(output, "         3  2026-06-13T18:53:53Z  gs://my-bucket/a/bar.txt") {
		t.Errorf("output missing expected file listing details: %q", output)
	}
	if !strings.Contains(output, "TOTAL: 2 objects, 6 bytes (6 B)") {
		t.Errorf("output missing expected totals: %q", output)
	}
}

func TestLsSubdirName(t *testing.T) {
	client := newMockClient()
	client.store["my-bucket"] = map[string][]byte{
		"a/bar.txt":   []byte("bar"),
		"a/b/foo.txt": []byte("foo"),
	}

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	// -d option: list matching subdirectory names instead of contents
	err := Ls(context.Background(), client, []string{"gs://my-bucket/a/b"}, false, false, false, true, false, "")
	w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	io.Copy(&buf, r)
	output := buf.String()

	expected := "gs://my-bucket/a/b/\n"
	if output != expected {
		t.Errorf("expected %q, got %q", expected, output)
	}
}
