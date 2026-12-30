// Test fixture for scripts/test-live.py. Never dials or forwards a request.
package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// A bounded download for testing counters and disconnecting live connections.
func stream(w io.Writer) {
	b := make([]byte, 32768)
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := w.Write(b); err != nil {
			return
		}
		time.Sleep(55 * time.Millisecond)
	}
}

func endpoint(label string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "CONNECT" {
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(10 * time.Second))
			fmt.Fprint(rw, "HTTP/1.1 200 Connection Established\r\n\r\n")
			rw.Flush()
			req, err := http.ReadRequest(bufio.NewReader(rw))
			if err != nil || req.Method != "GET" {
				return
			}
			defer req.Body.Close()
			if req.URL.Path == "/stream" {
				conn.SetDeadline(time.Now().Add(95 * time.Second))
				fmt.Fprint(conn, "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n")
				stream(conn)
				return
			}
			fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: 1\r\nConnection: close\r\n\r\n%s", label)
			return
		}
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		if r.URL.Path == "/stream" {
			stream(w)
			return
		}
		fmt.Fprint(w, label)
	}
}
func main() {
	go func() { log.Fatal(http.ListenAndServe(":9000", endpoint("A"))) }()
	log.Fatal(http.ListenAndServe(":9001", endpoint("B")))
}
