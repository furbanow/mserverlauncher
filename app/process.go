package app

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Process is a running Minecraft server.
type Process struct {
	// Lines receives what the server prints. It is closed once the server has
	// stopped, and must be read until then or the server ends up blocked.
	Lines chan string

	cmd   *exec.Cmd
	stdin io.WriteCloser
	err   error
}

// Start launches the server in the background.
func (s Server) Start() (*Process, error) {
	args := []string{"-Xmx1024M", "-Xms1024M"}
	if s.Fabric != "" {
		// Without this property, Fabric downloads Minecraft again.
		args = append(args, "-Dfabric.installer.server.gameJar=server.jar", "-jar", fabricJar, "nogui")
	} else {
		args = append(args, "-jar", "server.jar", "nogui")
	}
	cmd := exec.Command(JavaPath, args...)
	cmd.Dir = s.Path

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	err = cmd.Start()
	w.Close()
	if err != nil {
		stdin.Close()
		r.Close()
		return nil, err
	}

	p := &Process{Lines: make(chan string, 256), cmd: cmd, stdin: stdin}
	go func() {
		defer r.Close()
		reader := bufio.NewReader(r)
		for {
			line, err := reader.ReadString('\n')
			if line != "" {
				p.Lines <- strings.TrimRight(line, "\r\n")
			}
			if err != nil {
				break
			}
		}
		p.err = cmd.Wait()
		close(p.Lines)
	}()
	return p, nil
}

// Send writes a command in the console of the server.
func (p *Process) Send(command string) error {
	_, err := io.WriteString(p.stdin, command+"\n")
	return err
}

// Stop asks the server to save the world and stop; it takes a few seconds.
func (p *Process) Stop() error { return p.Send("stop") }

// Kill stops the server at once, without saving.
func (p *Process) Kill() error { return p.cmd.Process.Kill() }

// Err tells how the server ended. Only valid once Lines is closed.
func (p *Process) Err() error { return p.err }
