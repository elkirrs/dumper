package connect

import (
	"bytes"
	"context"
	connectDomain "dumper/internal/domain/connect"
	"dumper/pkg/logging"
	"dumper/pkg/utils/console"
	"dumper/pkg/utils/mask"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

type Connect struct {
	ctx     context.Context
	connect *connectDomain.Connect
	client  *ssh.Client
}

type trackedReader struct {
	reader io.Reader
	eof    chan struct{}
	once   sync.Once
}

func (r *trackedReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if errors.Is(err, io.EOF) {
		r.once.Do(func() { close(r.eof) })
	}
	return n, err
}

func NewApp(
	ctx context.Context,
	connect *connectDomain.Connect,
) *Connect {
	return &Connect{
		ctx:     ctx,
		connect: connect,
	}
}

func (c *Connect) buildSSHConfig() (*ssh.ClientConfig, error) {
	var authMethods []ssh.AuthMethod

	if c.connect.PrivateKey != "" {
		key, err := os.ReadFile(c.connect.PrivateKey)
		if err != nil {
			return nil, fmt.Errorf("error couldn't read SSH key: %v", err)
		}

		if c.connect.IsPassphrase && c.connect.Passphrase == "" {
			fmt.Printf("Enter the passphrase : ")
			passphrase, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Printf("\r")
			if err != nil {
				return nil, fmt.Errorf("input error: %v", err)
			}
			c.connect.Passphrase = strings.TrimSpace(string(passphrase))
		}

		var signer ssh.Signer
		if c.connect.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(key, []byte(c.connect.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(key)
		}

		if err != nil {
			return nil, fmt.Errorf("error couldn't parse SSH key: %v", err)
		}

		authMethods = append(authMethods, ssh.PublicKeys(signer))
	} else if c.connect.Password != "" {
		authMethods = append(authMethods, ssh.Password(c.connect.Password))
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("error the authentication method is not specified")
	}

	return &ssh.ClientConfig{
		User:            c.connect.Username,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}, nil
}

func (c *Connect) Connect() error {
	return c.ConnectContext(c.ctx)
}

func (c *Connect) ConnectContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	config, err := c.buildSSHConfig()
	if err != nil {
		return err
	}

	console.SafePrintln("Trying to connect to: %s", c.connect.Server)

	logging.L(c.ctx).Info(
		"Trying to test connection to ",
		logging.StringAttr("server", c.connect.Server),
	)

	address := net.JoinHostPort(c.connect.Server, c.connect.Port)
	dialer := net.Dialer{Timeout: config.Timeout}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("error couldn't connect via SSH: %v", err)
	}

	stopClose := context.AfterFunc(ctx, func() {
		_ = connection.Close()
	})
	defer stopClose()

	if err := connection.SetDeadline(time.Now().Add(config.Timeout)); err != nil {
		_ = connection.Close()
		return err
	}
	clientConn, channels, requests, err := ssh.NewClientConn(connection, address, config)
	if err != nil {
		_ = connection.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("error couldn't connect via SSH: %v", err)
	}
	if err := connection.SetDeadline(time.Time{}); err != nil {
		_ = clientConn.Close()
		return err
	}
	if err := ctx.Err(); err != nil {
		_ = clientConn.Close()
		return err
	}

	c.client = ssh.NewClient(clientConn, channels, requests)
	return nil
}

func (c *Connect) NewSession() (*ssh.Session, error) {
	if c.client == nil {
		return nil, fmt.Errorf("SSH client is not connected")
	}
	return c.client.NewSession()
}

func (c *Connect) newSessionContext(ctx context.Context) (*ssh.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	client := c.client
	if client == nil {
		return nil, fmt.Errorf("SSH client is not connected")
	}

	callbackDone := make(chan struct{})
	stopClose := context.AfterFunc(ctx, func() {
		_ = client.Close()
		close(callbackDone)
	})
	session, err := client.NewSession()
	if !stopClose() && ctx.Err() != nil {
		<-callbackDone
	}
	if ctx.Err() != nil {
		if session != nil {
			_ = session.Close()
		}
		return nil, ctx.Err()
	}
	return session, err
}

func (c *Connect) OpenFile(ctx context.Context, path string) (io.ReadCloser, func() error, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	session, err := c.newSessionContext(ctx)
	if err != nil {
		return nil, nil, err
	}

	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		return nil, nil, err
	}

	callbackDone := make(chan struct{})
	stopClose := context.AfterFunc(ctx, func() {
		_ = session.Close()
		close(callbackDone)
	})
	if err := session.Start(fmt.Sprintf("cat %s", path)); err != nil {
		stopClose()
		_ = session.Close()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, fmt.Errorf("failed to start remote file read: %w", err)
	}

	trackedStdout := &trackedReader{reader: stdout, eof: make(chan struct{})}
	var closeOnce sync.Once
	var closeErr error
	closeSession := func() error {
		closeOnce.Do(func() {
			var waitErr error
			select {
			case <-trackedStdout.eof:
				waitErr = session.Wait()
			default:
				_ = session.Close()
				waitErr = session.Wait()
			}
			if !stopClose() && ctx.Err() != nil {
				<-callbackDone
			}
			sessionErr := session.Close()
			if ctx.Err() != nil {
				closeErr = ctx.Err()
			} else {
				closeErr = errors.Join(waitErr, sessionErr)
			}
		})
		return closeErr
	}

	return io.NopCloser(trackedStdout), closeSession, nil
}

func (c *Connect) RunCommand(cmd string) (string, error) {
	return c.RunCommandContext(c.ctx, cmd)
}

func (c *Connect) RunCommandContext(ctx context.Context, cmd string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	session, err := c.newSessionContext(ctx)
	if err != nil {
		return "", err
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	checkBashCmd := "command -v bash >/dev/null 2>&1 && echo OK"
	checkSession, err := c.newSessionContext(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to check bash availability: %w", err)
	}
	var checkOut bytes.Buffer
	checkSession.Stdout = &checkOut
	if err := runSession(ctx, checkSession, checkBashCmd); err != nil {
		_ = checkSession.Close()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("failed to run bash check: %w", err)
	}
	_ = checkSession.Close()

	var fullCmd string
	escapedCmd := escapeForBash(cmd)
	if strings.Contains(checkOut.String(), "OK") {
		fullCmd = fmt.Sprintf(`bash -c 'set -o pipefail; %s'`, escapedCmd)
	} else {
		fullCmd = fmt.Sprintf(`sh -c '%s; exit ${PIPESTATUS[0]:-0}'`, escapedCmd)
	}

	err = runSession(ctx, session, fullCmd)
	output := stdout.String()
	errorOutput := stderr.String()

	if err != nil {
		if ctx.Err() != nil {
			return output + errorOutput, ctx.Err()
		}
		return output + errorOutput, fmt.Errorf(
			"command failed: %v\nstderr: %s",
			err, mask.Mask(errorOutput),
		)
	}

	return output, nil
}

func runSession(ctx context.Context, session *ssh.Session, command string) error {
	callbackDone := make(chan struct{})
	stopClose := context.AfterFunc(ctx, func() {
		_ = session.Close()
		close(callbackDone)
	})

	err := session.Run(command)
	if !stopClose() && ctx.Err() != nil {
		<-callbackDone
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (c *Connect) Client() *ssh.Client {
	return c.client
}

func (c *Connect) IsConnected() bool {
	if c.client == nil {
		return false
	}
	_, _, err := c.client.SendRequest("keepalive@openssh.com", true, nil)
	return err == nil
}

func (c *Connect) Reconnect() error {
	fmt.Println("[SSH] Attempting reconnect...")

	_ = c.Close()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-c.ctx.Done():
		return c.ctx.Err()
	case <-timer.C:
		return c.ConnectContext(c.ctx)
	}
}

func (c *Connect) TestConnection() error {
	_, err := c.RunCommand("true")
	return err
}

func (c *Connect) Close() error {
	if c.client != nil {
		err := c.client.Close()
		c.client = nil
		return err
	}
	return nil
}

func escapeForBash(cmd string) string {
	escaped := strings.ReplaceAll(cmd, `'`, `'\''`)
	return escaped
}
