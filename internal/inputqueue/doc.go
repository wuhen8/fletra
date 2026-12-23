// Package inputqueue serializes terminal writes on a dedicated goroutine with
// a bounded backlog, keeping the interface responsive when a remote stops
// draining its channel.
package inputqueue
