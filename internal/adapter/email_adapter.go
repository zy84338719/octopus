package adapter

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/oekit/concurrency/async"
	"github.com/oekit/pkg/stringx"
	"github.com/zy84338719/octopus/internal/infra"
	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// EmailAdapter 通道适配器：SMTP 邮件发送
type EmailAdapter struct{}

func NewEmailAdapter() *EmailAdapter { return &EmailAdapter{} }

func (a *EmailAdapter) Type() string { return "email" }

func (a *EmailAdapter) ValidateConfig(config map[string]interface{}) error {
	if _, ok := config["smtp_host"]; !ok {
		return fmt.Errorf("smtp_host is required")
	}
	if _, ok := config["username"]; !ok {
		return fmt.Errorf("username is required")
	}
	if _, ok := config["from"]; !ok {
		return fmt.Errorf("from is required")
	}
	return nil
}

func (a *EmailAdapter) Send(ctx context.Context, channel ChannelView, content string, msgType string) (*ChannelSendResult, error) {
	start := time.Now()
	result := &ChannelSendResult{}

	cfg, err := channel.ParseConfig()
	if err != nil {
		result.Error = err
		return result, err
	}

	if cfg.SmtpHost == "" || cfg.Username == "" || cfg.Password == "" || cfg.From == "" {
		err := fmt.Errorf("email config incomplete: smtp_host/username/password/from required")
		result.Error = err
		return result, err
	}

	// 收件人：从 config 的 phone_numbers 字段复用（约定：email 类型用此字段存收件人列表，逗号分隔）
	to := cfg.PhoneNumbers
	if to == "" {
		err := fmt.Errorf("no recipient configured (use phone_numbers field for email recipients)")
		result.Error = err
		return result, err
	}
	recipients := stringx.SplitByComma(to)

	// 构建邮件头
	subject := "消息通知"
	if cfg.SignName != "" {
		subject = cfg.SignName
	}

	headers := map[string]string{
		"From":         cfg.From,
		"To":           to,
		"Subject":      subject,
		"MIME-Version": "1.0",
	}

	// 根据 msgType 选择 Content-Type
	contentType := "text/plain; charset=UTF-8"
	if msgType == "markdown" || msgType == "html" {
		contentType = "text/html; charset=UTF-8"
		content = markdownToHTML(content)
	}
	headers["Content-Type"] = contentType

	// 组装邮件正文
	var msg strings.Builder
	for k, v := range headers {
		msg.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
	}
	msg.WriteString("\r\n")
	msg.WriteString(content)

	// 发送（JoinHostPort：IPv6 主机名/字面量补括号，Sprintf 拼接对 :: 字面量会产出坏地址）
	addr := net.JoinHostPort(cfg.SmtpHost, strconv.Itoa(cfg.SmtpPort))
	if cfg.SmtpPort == 0 {
		addr = net.JoinHostPort(cfg.SmtpHost, "465")
	}

	var sendErr error
	if cfg.UseTLS || cfg.SmtpPort == 465 {
		sendErr = sendWithTLS(ctx, addr, cfg.Username, cfg.Password, cfg.From, recipients, msg.String())
	} else {
		sendErr = sendPlain(ctx, addr, cfg.Username, cfg.Password, cfg.From, recipients, msg.String())
	}

	result.Duration = time.Since(start).Milliseconds()
	if sendErr != nil {
		result.Error = sendErr
		result.StatusCode = 0
		return result, sendErr
	}

	result.StatusCode = 200
	return result, nil
}

const (
	smtpDialTimeout = 10 * time.Second
	smtpIOTimeout   = 60 * time.Second
)

// sendPlain 明文连接（服务端支持时升级 STARTTLS），带拨号超时与 IO deadline，
// 避免 SMTP 服务器黑洞时 goroutine 永久挂死。拨号走 infra.OutboundDialFunc：
// smtp_host 是通道配置（普通用户可写），必须与 HTTP 出站同一套 SSRF 防护。
func sendPlain(ctx context.Context, addr, username, password, from string, recipients []string, msg string) error {
	dctx, cancel := context.WithTimeout(ctx, smtpDialTimeout)
	defer cancel()
	conn, err := infra.OutboundDialFunc(dctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("SMTP dial failed: %w", err)
	}
	host, _, _ := net.SplitHostPort(addr)
	return sendOnConn(ctx, conn, host, username, password, from, recipients, msg, true)
}

// sendWithTLS 隐式 TLS（465 端口），带拨号超时与 IO deadline；拨号同样过出站防护。
func sendWithTLS(ctx context.Context, addr, username, password, from string, recipients []string, msg string) error {
	host, _, _ := net.SplitHostPort(addr)
	dctx, cancel := context.WithTimeout(ctx, smtpDialTimeout)
	defer cancel()
	rawConn, err := infra.OutboundDialFunc(dctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("TLS dial failed: %w", err)
	}
	tlsConn := tls.Client(rawConn, &tls.Config{ServerName: host})
	if err := tlsConn.HandshakeContext(dctx); err != nil {
		_ = rawConn.Close()
		return fmt.Errorf("TLS dial failed: %w", err)
	}
	return sendOnConn(ctx, tlsConn, host, username, password, from, recipients, msg, false)
}

// sendOnConn 在已建立的连接上完成 SMTP 会话；deadline 保证阻塞 IO 一定能超时返回
func sendOnConn(ctx context.Context, conn net.Conn, host, username, password, from string, recipients []string, msg string, tryStartTLS bool) error {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(smtpIOTimeout))
	// ctx 取消时立即中断阻塞中的 IO（GoSafe 兜底 panic，stop 关闭后自动退出）
	stop := make(chan struct{})
	defer close(stop)
	async.GoSafe(func() {
		select {
		case <-ctx.Done():
			_ = conn.SetDeadline(time.Now())
		case <-stop:
		}
	})

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("SMTP client failed: %w", err)
	}
	defer client.Close()

	if err = client.Hello(host); err != nil {
		return fmt.Errorf("SMTP hello failed: %w", err)
	}

	if tryStartTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err = client.StartTLS(&tls.Config{ServerName: host}); err != nil {
				return fmt.Errorf("STARTTLS failed: %w", err)
			}
		}
	}

	if ok, _ := client.Extension("AUTH"); ok {
		auth := smtp.PlainAuth("", username, password, host)
		if err = client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP auth failed: %w", err)
		}
	}
	if err = client.Mail(from); err != nil {
		return fmt.Errorf("SMTP mail failed: %w", err)
	}
	for _, r := range recipients {
		if err = client.Rcpt(strings.TrimSpace(r)); err != nil {
			return fmt.Errorf("SMTP rcpt %s failed: %w", r, err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP data failed: %w", err)
	}
	if _, err = writer.Write([]byte(msg)); err != nil {
		return fmt.Errorf("SMTP write failed: %w", err)
	}
	if err = writer.Close(); err != nil {
		return fmt.Errorf("SMTP close failed: %w", err)
	}

	return client.Quit()
}

// markdownToHTML 简单的 Markdown → HTML 转换
func markdownToHTML(md string) string {
	lines := strings.Split(md, "\n")
	var result strings.Builder
	result.WriteString("<div style=\"font-family: -apple-system, sans-serif; line-height: 1.6;\">")

	inList := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if inList {
				result.WriteString("</ul>")
				inList = false
			}
			result.WriteString("<br>")
			continue
		}

		// 标题
		if strings.HasPrefix(trimmed, "### ") {
			result.WriteString("<h3>" + trimmed[4:] + "</h3>")
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			result.WriteString("<h2>" + trimmed[3:] + "</h2>")
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			result.WriteString("<h1>" + trimmed[2:] + "</h1>")
			continue
		}

		// 列表
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			if !inList {
				result.WriteString("<ul>")
				inList = true
			}
			result.WriteString("<li>" + trimmed[2:] + "</li>")
			continue
		}

		// 加粗
		processed := trimmed
		for {
			start := strings.Index(processed, "**")
			if start == -1 {
				break
			}
			end := strings.Index(processed[start+2:], "**")
			if end == -1 {
				break
			}
			end += start + 2
			bold := processed[start+2 : end]
			processed = processed[:start] + "<strong>" + bold + "</strong>" + processed[end+2:]
		}

		result.WriteString("<p>" + processed + "</p>")
	}

	if inList {
		result.WriteString("</ul>")
	}
	result.WriteString("</div>")
	return result.String()
}

// TestConfig 实现 ConfigTester：校验 SMTP 配置完整性
func (a *EmailAdapter) TestConfig(cfg *channelcfg.ChannelConfig) (bool, string) {
	if cfg.SmtpHost == "" || cfg.Username == "" {
		return false, "SMTP 配置不完整"
	}
	return true, fmt.Sprintf("SMTP 已配置: %s:%d", cfg.SmtpHost, cfg.SmtpPort)
}
