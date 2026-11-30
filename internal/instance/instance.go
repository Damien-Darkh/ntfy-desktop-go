// Package instance makes sure only one copy of the app runs per user session.
//
// The first copy listens on a fixed loopback port. A second copy connects to
// it, asks the first one to show its window, and exits. Only the standard
// library is used, so it works the same on Linux and Windows.
package instance

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"strings"
	"time"
)

const (
	addr  = "127.0.0.1:47329"
	hello = "ntfy-desktop" // greeting that proves the listener is our app
)

// Server is the first instance's listener.
type Server struct {
	ln net.Listener
}

// Acquire claims the single-instance port.
//
//   - First copy: returns a Server and alreadyRunning == false.
//   - Another copy is running: it is asked to show its window, and
//     alreadyRunning is true. The caller should exit.
//   - Port taken by something else: returns (nil, false) so the app still
//     starts, just without the single-instance protection.
func Acquire() (srv *Server, alreadyRunning bool) {
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return &Server{ln: ln}, false
	}
	if signalRunning() {
		return nil, true
	}
	log.Printf("single-instance check unavailable (%v); starting anyway", err)
	return nil, false
}

// Serve answers other copies until Close is called. onShow runs, in its own
// goroutine, whenever another copy asks for the window. Run Serve in a goroutine.
func (s *Server) Serve(onShow func()) {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return // listener closed
		}
		go handle(conn, onShow)
	}
}

// Close stops listening.
func (s *Server) Close() { _ = s.ln.Close() }

func handle(c net.Conn, onShow func()) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := fmt.Fprintf(c, "%s\n", hello); err != nil {
		return
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err == nil && strings.TrimSpace(line) == "show" {
		onShow()
	}
}

// signalRunning contacts the listener, checks that it is our app, and asks it
// to show its window.
func signalRunning() bool {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != hello {
		return false
	}
	_, err = conn.Write([]byte("show\n"))
	return err == nil
}
