package adapter

// Email SMTP 接线测试：内建最小 SMTP 服务器锁会话契约——
// 信封（MAIL FROM/RCPT TO）、AUTH PLAIN、DATA 头部构造（From/To/Subject/Content-Type）、
// markdown→HTML 转换。sendPlain 直连 TCP（不过共享 HTTP 客户端），loopback 无需 SSRF 放行。
import (
	"bufio"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zy84338719/octopus/pkg/channelcfg"
)

// miniSMTPServer 最小 SMTP 会话：按状态机应答并捕获信封与 DATA 全文
type miniSMTPServer struct {
	listener net.Listener
	MailFrom string
	RcptTo   []string
	Data     string
	AuthSeen bool
}

func newMiniSMTP(t *testing.T) *miniSMTPServer {
	t.Helper()
	// SMTP 拨号已接出站 SSRF 防护：loopback 测试目标需显式放行
	allowPrivateGuard(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &miniSMTPServer{listener: l}
	go s.serve()
	t.Cleanup(func() { _ = l.Close() })
	return s
}

func (s *miniSMTPServer) addr() string { return s.listener.Addr().String() }

func (s *miniSMTPServer) serve() {
	conn, err := s.listener.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	w := bufio.NewWriter(conn)
	r := bufio.NewReader(conn)
	write := func(line string) {
		_, _ = w.WriteString(line + "\r\n")
		_ = w.Flush()
	}
	write("220 mini ESMTP")
	inData := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimRight(line, "\r\n")
		if inData {
			if cmd == "." {
				write("250 queued")
				inData = false
			} else {
				s.Data += cmd + "\n"
			}
			continue
		}
		upper := strings.ToUpper(cmd)
		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			write("250-mini")
			write("250 AUTH PLAIN")
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			s.AuthSeen = true
			write("235 ok")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			s.MailFrom = cmd[len("MAIL FROM:"):]
			write("250 ok")
		case strings.HasPrefix(upper, "RCPT TO:"):
			s.RcptTo = append(s.RcptTo, cmd[len("RCPT TO:"):])
			write("250 ok")
		case upper == "DATA":
			write("354 go")
			inData = true
		case upper == "QUIT":
			write("221 bye")
			return
		default:
			write("250 ok")
		}
	}
}

func TestEmailSendPlainSession(t *testing.T) {
	srv := newMiniSMTP(t)
	host, portStr, _ := net.SplitHostPort(srv.addr())
	port, _ := strconv.Atoi(portStr)

	adp := NewEmailAdapter()
	view := slackFakeView{cfg: channelcfg.ChannelConfig{
		SmtpHost:     host,
		SmtpPort:     port,
		Username:     "user@example.com",
		Password:     "secret",
		From:         "noreply@example.com",
		PhoneNumbers: "a@x.com,b@y.com",
		SignName:     "发布通知",
	}}
	res, err := adp.Send(t.Context(), view, "正文内容", "")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("send failed: status=%d err=%v", res.StatusCode, err)
	}
	if !srv.AuthSeen {
		t.Fatal("AUTH PLAIN 未发生（服务器已广告 AUTH）")
	}
	if !strings.Contains(srv.MailFrom, "noreply@example.com") {
		t.Fatalf("MAIL FROM 不符: %q", srv.MailFrom)
	}
	if len(srv.RcptTo) != 2 {
		t.Fatalf("RCPT 应有两个收件人: %v", srv.RcptTo)
	}
	for _, h := range []string{"From: noreply@example.com", "To: a@x.com,b@y.com", "Subject: 发布通知", "Content-Type: text/plain; charset=UTF-8"} {
		if !strings.Contains(srv.Data, h) {
			t.Fatalf("DATA 缺头部 %q:\n%s", h, srv.Data)
		}
	}
}

func TestEmailMarkdownConverts(t *testing.T) {
	srv := newMiniSMTP(t)
	host, portStr, _ := net.SplitHostPort(srv.addr())
	port, _ := strconv.Atoi(portStr)

	view := slackFakeView{cfg: channelcfg.ChannelConfig{
		SmtpHost: host, SmtpPort: port, Username: "u@e.com", Password: "p",
		From: "f@e.com", PhoneNumbers: "z@x.com", SignName: "富文本",
	}}
	if _, err := NewEmailAdapter().Send(t.Context(), view, "# 标题\n- 项一", "markdown"); err != nil {
		t.Fatalf("markdown send failed: %v", err)
	}
	if !strings.Contains(srv.Data, "Content-Type: text/html") {
		t.Fatalf("markdown 应转 html: %s", srv.Data)
	}
	if !strings.Contains(srv.Data, "<h1>标题</h1>") || !strings.Contains(srv.Data, "<li>项一</li>") {
		t.Fatalf("markdown 转换不符:\n%s", srv.Data)
	}
}

// TestEmailTLSBranchLocks TLS 分支选择：UseTLS=true 或端口 465 走隐式 TLS——
// 对明文服务器发起 TLS 握手必然失败，借此锁定分支选择与错误形态
func TestEmailTLSBranchLocks(t *testing.T) {
	srv := newMiniSMTP(t) // 明文服务器
	host, portStr, _ := net.SplitHostPort(srv.addr())
	port, _ := strconv.Atoi(portStr)

	view := slackFakeView{cfg: channelcfg.ChannelConfig{
		SmtpHost: host, SmtpPort: port, UseTLS: true, Username: "u@e.com", Password: "p",
		From: "f@e.com", PhoneNumbers: "z@x.com",
	}}
	_, err := NewEmailAdapter().Send(t.Context(), view, "x", "")
	if err == nil || !strings.Contains(err.Error(), "TLS dial failed") {
		t.Fatalf("UseTLS 对明文端应 TLS 握手失败: %v", err)
	}
}
