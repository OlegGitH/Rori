package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Mail transport security modes.
const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
	SecurityNone     = "none"
)

// MailConfig is the deployment's outgoing mail server. It comes from the
// service environment, never from a request.
type MailConfig struct {
	Host, Username, Password, From string
	Port                           int
	Security                       string
}

// Validate checks the settings. Unencrypted delivery is refused outside
// development because the password and the message would cross the network
// in the clear.
func (m MailConfig) Validate(production bool) error {
	address, err := mail.ParseAddress(m.From)
	switch {
	case m.Host == "" || strings.ContainsAny(m.Host, " /\r\n") || m.Port < 1 || m.Port > 65535:
		return errors.New("the SMTP host and port are required")
	case err != nil || strings.ContainsAny(m.From, "\r\n"):
		return errors.New("RORI_SMTP_FROM must be an email address, optionally with a display name")
	case m.Security != SecurityStartTLS && m.Security != SecurityTLS && m.Security != SecurityNone:
		return errors.New("RORI_SMTP_SECURITY must be starttls, tls or none")
	case m.Security == SecurityNone && production:
		return errors.New("RORI_SMTP_SECURITY=none is not allowed in production")
	case (m.Username == "") != (m.Password == ""):
		return errors.New("RORI_SMTP_USERNAME and RORI_SMTP_PASSWORD must be set together")
	case address.Address == "":
		return errors.New("RORI_SMTP_FROM has no address")
	}
	return nil
}

// Send delivers one plain-text message to recipients, which must already be
// validated. The subject is encoded so it cannot inject headers.
func (m MailConfig) Send(ctx context.Context, recipients []string, subject, body string) error {
	if len(recipients) == 0 {
		return errors.New("no recipients")
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return errors.New("the sender address is invalid")
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(30 * time.Second)
	}
	dialer := net.Dialer{Deadline: deadline}
	address := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	tlsConfig := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}
	var connection net.Conn
	if m.Security == SecurityTLS {
		connection, err = (&tls.Dialer{NetDialer: &dialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		connection, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return errors.New("the mail server could not be reached")
	}
	defer connection.Close()
	_ = connection.SetDeadline(deadline)
	client, err := smtp.NewClient(connection, m.Host)
	if err != nil {
		return errors.New("the mail server did not greet properly")
	}
	defer client.Close()
	if m.Security == SecurityStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS")
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			return errors.New("the mail server's TLS handshake failed")
		}
	}
	if m.Username != "" {
		if err = client.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
			return errors.New("the mail server rejected the credentials")
		}
	}
	if err = client.Mail(from.Address); err != nil {
		return fmt.Errorf("the mail server refused the sender: %s", smtpReason(err))
	}
	for _, recipient := range recipients {
		if err = client.Rcpt(recipient); err != nil {
			return fmt.Errorf("the mail server refused %s: %s", recipient, smtpReason(err))
		}
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("the mail server refused the message: %s", smtpReason(err))
	}
	if _, err = writer.Write(buildMessage(m.From, from.Address, recipients, subject, body)); err != nil {
		return errors.New("the message could not be written")
	}
	if err = writer.Close(); err != nil {
		return fmt.Errorf("the mail server did not accept the message: %s", smtpReason(err))
	}
	return client.Quit()
}

// smtpReason keeps the server's status line, which names the problem, and
// drops anything beyond a short line.
func smtpReason(err error) string { return clean(err.Error(), 160) }

func buildMessage(from, fromAddress string, recipients []string, subject, body string) []byte {
	identity := make([]byte, 12)
	_, _ = rand.Read(identity)
	domain := "rori.invalid"
	if at := strings.LastIndex(fromAddress, "@"); at >= 0 && at+1 < len(fromAddress) {
		domain = fromAddress[at+1:]
	}
	var out bytes.Buffer
	header := func(name, value string) { out.WriteString(name + ": " + value + "\r\n") }
	header("From", from)
	header("To", strings.Join(recipients, ", "))
	header("Subject", mime.QEncoding.Encode("utf-8", clean(subject, 200)))
	header("Date", time.Now().UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(identity)+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", `text/plain; charset="utf-8"`)
	header("Content-Transfer-Encoding", "quoted-printable")
	header("Auto-Submitted", "auto-generated")
	out.WriteString("\r\n")
	encoder := quotedprintable.NewWriter(&out)
	_, _ = encoder.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	_ = encoder.Close()
	return out.Bytes()
}
