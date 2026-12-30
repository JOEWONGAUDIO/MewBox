package panel

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"mewbox/internal/kernel"
)

const sessionName = "mewbox_session"
const lifetime = 12 * time.Hour

type verifier struct {
	Salt     string
	Digest   []byte
	Username string `json:",omitempty"` // Empty for native installations and legacy Docker volumes.
}
type attempts struct {
	until time.Time
	count int
}
type auth struct {
	mu        sync.Mutex
	dir       string
	key       verifier
	canSetup  bool
	consented bool
	sessions  map[string]time.Time
	failures  map[string]attempts
}

func validCredential(value string, min, max int) bool {
	return len(value) >= min && len(value) <= max && utf8.ValidString(value) &&
		strings.TrimSpace(value) == value && strings.IndexFunc(value, unicode.IsControl) < 0 &&
		!strings.ContainsAny(value, "\u2028\u2029")
}

const adminPasswordRule = "管理密码须为 12 至 128 字节，首尾不能有空格，不能包含换行或控制字符"

func derive(password, salt string) []byte {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	} // Fixed, valid key length.
	return key
}

func makeVerifier(password string) verifier {
	salt := rand.Text()
	return verifier{Salt: salt, Digest: derive(password, salt)}
}

var errPasswordReuse = errors.New("请为代理和管理面板设置不同的密码")

func (a *auth) matchesPassword(pass string) bool {
	a.mu.Lock()
	key := a.key
	a.mu.Unlock()
	return subtle.ConstantTimeCompare(key.Digest, derive(pass, key.Salt)) == 1
}

// InitAdmin accepts only the raw password from the installation wizard.
func InitAdmin(dir string, input io.Reader) error {
	raw, err := io.ReadAll(io.LimitReader(input, 129))
	defer clear(raw)
	if err != nil {
		return errors.New("无法读取初始管理密码")
	}
	password := string(raw)
	if !validCredential(password, 12, 128) {
		return errors.New(adminPasswordRule)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return publishAdmin(dir, makeVerifier(password))
}

// Both installation paths publish a completed verifier using a same-directory
// hard link. Unlike Rename, Link cannot replace a concurrent installer's file.
func publishAdmin(dir string, key verifier) error {
	for _, name := range []string{"admin.json", "admin-password.txt"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return errors.New("管理凭据已存在，拒绝覆盖")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	f, err := os.CreateTemp(dir, ".init-admin-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(key); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(f.Name(), filepath.Join(dir, "admin.json")); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// A lost credential file must never expose an existing installation to setup.
// Check for dangling links too. A verification report alone has no account.
func freshVolume(dir string) error {
	for _, name := range []string{"admin.json", "admin-password.txt", "config.json", "consent.json", "proxy-password.txt"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return errors.New("数据目录中已有安装记录但未找到有效的管理凭据，请恢复原凭据或使用新的数据目录")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func newAuth(dir string, requireVerifier bool) (*auth, error) {
	a := &auth{dir: dir, sessions: map[string]time.Time{}, failures: map[string]attempts{}}
	b, err := os.ReadFile(filepath.Join(dir, "admin.json"))
	if errors.Is(err, os.ErrNotExist) {
		if requireVerifier {
			return nil, errors.New("尚未初始化管理凭据，请先通过安装向导设置密码")
		}
		// Never generate another bootstrap password. Preserve the original
		// password-only login for volumes that already contain one.
		legacy, err := os.ReadFile(filepath.Join(dir, "admin-password.txt"))
		if errors.Is(err, os.ErrNotExist) {
			if err := freshVolume(dir); err != nil {
				return nil, err
			}
			a.canSetup = true
			return a, nil
		}
		if err != nil {
			return nil, err
		}
		pass := strings.TrimSpace(string(legacy))
		if len(pass) < 12 || len(pass) > 128 || strings.ContainsAny(pass, ":\r\n") {
			return nil, errors.New("invalid password file: admin-password.txt")
		}
		a.key = makeVerifier(pass)
	} else if err != nil {
		return nil, err
	} else if json.Unmarshal(b, &a.key) != nil || len(a.key.Salt) < 16 || len(a.key.Digest) != 32 ||
		a.key.Username != "" && (requireVerifier || !validCredential(a.key.Username, 1, 64)) {
		return nil, errors.New("invalid admin.json")
	}
	a.consented = hasConsent(dir)
	return a, nil
}

func (s *Panel) SetupRequired() bool {
	s.auth.mu.Lock()
	defer s.auth.mu.Unlock()
	return s.auth.canSetup
}

func (a *auth) setup(w http.ResponseWriter, r *http.Request, username, password string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.canSetup {
		fail(w, 409, "管理员账号已设置，请登录")
		return
	}
	if !validCredential(username, 1, 64) {
		fail(w, 400, "管理员账号须为 1 至 64 字节，首尾不能有空格，不能包含换行或控制字符")
		return
	}
	if !validCredential(password, 12, 128) {
		fail(w, 400, adminPasswordRule)
		return
	}
	key := makeVerifier(password)
	key.Username = username
	if freshVolume(a.dir) != nil || publishAdmin(a.dir, key) != nil {
		fail(w, 500, "无法创建管理员账号，请检查数据目录权限和剩余空间后重试")
		return
	}
	a.key = key
	a.canSetup = false
	a.issueSession(w, r)
}

func (a *auth) get(r *http.Request) (token string, consentRequired bool) {
	c, err := r.Cookie(sessionName)
	if err != nil {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !time.Now().Before(a.sessions[c.Value]) {
		delete(a.sessions, c.Value)
		return "", false
	}
	return c.Value, !a.consented
}

func cookie(w http.ResponseWriter, r *http.Request, token string) {
	age := int(lifetime.Seconds())
	if token == "" {
		age = -1
	}
	secure := r.TLS != nil || strings.HasPrefix(r.Header.Get("Origin"), "https://")
	http.SetCookie(w, &http.Cookie{Name: sessionName, Value: token, MaxAge: age, Path: "/api/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode})
}

func (a *auth) login(w http.ResponseWriter, r *http.Request, username, pass string) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.canSetup {
		fail(w, 409, "请先创建管理员账号")
		return
	}
	now := time.Now()
	for key, f := range a.failures {
		if !now.Before(f.until) {
			delete(a.failures, key)
		}
	}
	f := a.failures[ip]
	if f.count >= 6 || len(a.failures) >= 2048 {
		fail(w, 429, "登录尝试过多，请稍后再试")
		return
	}
	if len(pass) > 128 || subtle.ConstantTimeCompare(a.key.Digest, derive(pass, a.key.Salt)) != 1 || username != a.key.Username {
		if f.count == 0 {
			f.until = now.Add(time.Minute)
		}
		f.count++
		a.failures[ip] = f
		if a.key.Username != "" {
			fail(w, 401, "管理员账号或密码有误")
		} else {
			fail(w, 401, "管理密码有误")
		}
		return
	}
	delete(a.failures, ip)
	a.issueSession(w, r)
}

// Called with a.mu held, only after successful authentication or setup.
func (a *auth) issueSession(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	for key, expiry := range a.sessions {
		if !now.Before(expiry) {
			delete(a.sessions, key)
		}
	}
	if len(a.sessions) >= 64 {
		var oldest string
		for key, expiry := range a.sessions {
			if oldest == "" || expiry.Before(a.sessions[oldest]) {
				oldest = key
			}
		}
		delete(a.sessions, oldest)
	}
	token := rand.Text()
	a.sessions[token] = now.Add(lifetime)
	cookie(w, r, token)
	reply(w, 200, map[string]bool{"ok": true, "consentRequired": !a.consented})
}

func (a *auth) logout(w http.ResponseWriter, r *http.Request, token string) {
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
	cookie(w, r, "")
	reply(w, 200, ok)
}

func (s *Panel) changePassword(w http.ResponseWriter, r *http.Request, token, pass string) {
	if len(pass) < 12 || len(pass) > 128 || strings.TrimSpace(pass) != pass {
		fail(w, 400, "密码须为 12 至 128 字节，首尾不能有空格")
		return
	}
	// Serialize both types of password edits so concurrent requests can't
	// pass the separation check with the same new value.
	if !s.writer.TryLock() {
		fail(w, 409, errBusy.Error())
		return
	}
	defer s.writer.Unlock()
	s.mu.Lock()
	proxyPassword := s.cfg.ProxyPassword
	s.mu.Unlock()
	a := s.auth
	a.mu.Lock()
	defer a.mu.Unlock()
	if !time.Now().Before(a.sessions[token]) {
		fail(w, 401, "登录已过期")
		return
	}
	if subtle.ConstantTimeCompare([]byte(pass), []byte(proxyPassword)) == 1 {
		fail(w, 400, errPasswordReuse.Error())
		return
	}
	next := makeVerifier(pass)
	next.Username = a.key.Username
	data, _ := json.Marshal(next)
	if kernel.WriteAtomic(filepath.Join(a.dir, "admin.json"), data) != nil {
		fail(w, 500, "无法保存新密码")
		return
	}
	a.key = next
	clear(a.sessions)
	_ = os.Remove(filepath.Join(a.dir, "admin-password.txt"))
	cookie(w, r, "")
	reply(w, 200, ok)
}
