package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"path"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wenlng/go-captcha-assets/resources/imagesv2"
	"github.com/wenlng/go-captcha-assets/resources/tiles"
	"github.com/wenlng/go-captcha/v2/base/option"
	"github.com/wenlng/go-captcha/v2/slide"
	_ "modernc.org/sqlite"
)

var (
	buildCommit  = "dev"
	buildVersion = "dev"
	buildTime    = "unknown"
	buildImage   = "local"
)

//go:embed web/*
var webFS embed.FS

type app struct {
	db            *sql.DB
	adminPath     string
	widgetVersion string
	sessions      map[string]time.Time
	mu            sync.Mutex
	captcha       slide.Captcha
	captchaMu     sync.Mutex
	captchaTokens map[string]loginCaptcha
}

type loginCaptcha struct {
	block       *slide.Block
	masterImage []byte
	tileImage   []byte
	expiresAt   time.Time
}

type apiResponse struct {
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

func main() {
	dataDir := getenv("CHATLET_DATA_DIR", "./data")
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite", path.Join(dataDir, "chat.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = migrate(db); err != nil {
		log.Fatal(err)
	}
	adminPath := setting(db, "system.admin_path")
	if adminPath == "" {
		adminPath = "manager-" + randomString(10)
		setSetting(db, "system.admin_path", adminPath)
	}
	if len(os.Args) > 1 {
		a := &app{db: db, adminPath: adminPath}
		a.command(os.Args[1:])
		return
	}
	captcha, captchaErr := newLoginCaptcha()
	if captchaErr != nil {
		log.Fatal(captchaErr)
	}
	a := &app{db: db, adminPath: adminPath, widgetVersion: strconv.FormatInt(time.Now().Unix(), 10), sessions: map[string]time.Time{}, captcha: captcha, captchaTokens: map[string]loginCaptcha{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/w/widget.js", a.widget)
	mux.HandleFunc("/w/demo", a.demo)
	mux.HandleFunc("/w/config", a.publicConfig)
	mux.HandleFunc("/w/captcha", a.publicCaptcha)
	mux.HandleFunc("/w/captcha/image", a.captchaImage)
	mux.HandleFunc("/w/messages", a.publicMessages)
	mux.HandleFunc("/w/email", a.publicEmail)
	mux.HandleFunc("/", a.dynamic)
	addr := getenv("CHATLET_ADDR", ":8080")
	log.Printf("Chatlet listening on %s", addr)
	if setting(db, "system.initialized") != "true" {
		log.Printf("首次启动初始化地址: http://localhost%s/%s", addr, adminPath)
	}
	log.Fatal(http.ListenAndServe(addr, logging(mux)))
}

func (a *app) command(args []string) {
	if len(args) == 0 {
		return
	}
	switch args[0] {
	case "info":
		a.printInfo()
	case "reset-admin":
		if len(args) > 1 && args[1] == "--regen-path" {
			a.adminPath = "manager-" + randomString(10)
			setSetting(a.db, "system.admin_path", a.adminPath)
			fmt.Printf("管理后台地址: http://localhost:8080/%s\n", a.adminPath)
			return
		}
		if len(args) > 1 && args[1] == "--password" {
			password := os.Getenv("CHATLET_ADMIN_PASSWORD")
			if len(password) < 8 {
				fmt.Println("请先设置 CHATLET_ADMIN_PASSWORD，且至少 8 位")
				return
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil {
				fmt.Println("密码重置失败:", err)
				return
			}
			setSetting(a.db, "system.admin_password_hash", string(hash))
			fmt.Println("管理员密码已重置")
			return
		}
		fmt.Println("用法: chatlet reset-admin --regen-path | --password")
	default:
		fmt.Println("用法: chatlet info | reset-admin --regen-path | reset-admin --password")
	}
}

func newLoginCaptcha() (slide.Captcha, error) {
	backgrounds, err := imagesv2.GetImages()
	if err != nil {
		return nil, err
	}
	assetGraphs, err := tiles.GetTiles()
	if err != nil {
		return nil, err
	}
	graphs := make([]*slide.GraphImage, 0, len(assetGraphs))
	for _, graph := range assetGraphs {
		graphs = append(graphs, &slide.GraphImage{
			OverlayImage: graph.OverlayImage,
			ShadowImage:  graph.ShadowImage,
			MaskImage:    graph.MaskImage,
		})
	}
	builder := slide.NewBuilder(
		slide.WithImageSize(option.Size{Width: 300, Height: 180}),
		slide.WithRangeGraphSize(option.RangeVal{Min: 42, Max: 54}),
	)
	builder.SetResources(
		slide.WithBackgrounds(backgrounds),
		slide.WithGraphImages(graphs),
	)
	return builder.Make(), nil
}

func (a *app) printInfo() {
	addr := getenv("CHATLET_ADDR", ":8080")
	dataDir := getenv("CHATLET_DATA_DIR", "./data")
	initialized := setting(a.db, "system.initialized") == "true"
	adminURL := "http://localhost" + addr + "/" + a.adminPath
	fmt.Println("Chatlet 运行信息")
	fmt.Printf("管理后台地址: %s\n", adminURL)
	fmt.Printf("管理员用户名: %s\n", coalesce(setting(a.db, "system.admin_username"), "未初始化"))
	fmt.Printf("初始化状态: %s\n", map[bool]string{true: "已完成", false: "未完成"}[initialized])
	fmt.Printf("构建版本: %s\n", buildVersion)
	fmt.Printf("镜像标识: %s\n", buildImage)
	fmt.Printf("构建 commit: %s\n", buildCommit)
	fmt.Printf("commit 短 ID: %s\n", shortCommit(buildCommit))
	fmt.Printf("构建时间: %s\n", buildTime)
	fmt.Printf("运行环境: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Printf("Go 版本: %s\n", runtime.Version())
	fmt.Printf("监听地址: %s\n", addr)
	fmt.Printf("数据目录: %s\n", dataDir)
	fmt.Printf("数据库: %s\n", path.Join(dataDir, "chat.db"))
	fmt.Printf("SMTP 配置: %s\n", map[bool]string{true: "已配置", false: "未配置"}[smtpConfigured()])
	for _, item := range []struct {
		label string
		table string
	}{
		{"站点数量", "sites"}, {"会话数量", "conversations"}, {"消息数量", "messages"},
	} {
		var count int
		if err := a.db.QueryRow("SELECT COUNT(*) FROM " + item.table).Scan(&count); err == nil {
			fmt.Printf("%s: %d\n", item.label, count)
		}
	}
	fmt.Println("管理员密码: 无法读取明文密码，可使用 reset-admin --password 重置")
}

func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func smtpConfigured() bool {
	for _, key := range []string{"CHATLET_SMTP_HOST", "CHATLET_SMTP_USERNAME", "CHATLET_SMTP_PASSWORD"} {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			return false
		}
	}
	return true
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS sites (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, site_token TEXT NOT NULL UNIQUE, allowed_origins TEXT DEFAULT '*', welcome_msg TEXT DEFAULT '您好，请问有什么可以帮您？', widget_config TEXT DEFAULT '{}', created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS conversations (id INTEGER PRIMARY KEY AUTOINCREMENT, site_id INTEGER NOT NULL, visitor_token TEXT NOT NULL UNIQUE, visitor_email TEXT DEFAULT '', visitor_ip TEXT DEFAULT '', user_agent TEXT DEFAULT '', status TEXT DEFAULT 'open', unread_admin INTEGER DEFAULT 0, last_visitor_seen INTEGER DEFAULT 0, last_admin_mail_at INTEGER DEFAULT 0, last_message_at INTEGER NOT NULL, created_at INTEGER NOT NULL, FOREIGN KEY(site_id) REFERENCES sites(id));
CREATE INDEX IF NOT EXISTS idx_conv_site_last ON conversations(site_id,last_message_at DESC);
CREATE TABLE IF NOT EXISTS messages (id INTEGER PRIMARY KEY AUTOINCREMENT, conversation_id INTEGER NOT NULL, sender_type TEXT NOT NULL, content TEXT NOT NULL, visitor_email TEXT DEFAULT '', created_at INTEGER NOT NULL, FOREIGN KEY(conversation_id) REFERENCES conversations(id));
CREATE INDEX IF NOT EXISTS idx_msg_conv_id ON messages(conversation_id,id ASC);`)
	if err != nil {
		return err
	}
	var hasVisitorEmail bool
	rows, queryErr := db.Query("PRAGMA table_info(messages)")
	if queryErr == nil {
		defer rows.Close()
		for rows.Next() {
			var cid, notNull, pk int
			var name, columnType string
			var defaultValue any
			if rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk) == nil && name == "visitor_email" {
				hasVisitorEmail = true
			}
		}
	}
	if !hasVisitorEmail {
		if _, err = db.Exec("ALTER TABLE messages ADD COLUMN visitor_email TEXT DEFAULT ''"); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) dynamic(w http.ResponseWriter, r *http.Request) {
	prefix := "/" + a.adminPath
	if r.URL.Path == prefix || r.URL.Path == prefix+"/" || r.URL.Path == prefix+"/inbox" || r.URL.Path == prefix+"/sites" || r.URL.Path == prefix+"/settings" || r.URL.Path == prefix+"/database" {
		a.adminPage(w)
		return
	}
	if strings.HasPrefix(r.URL.Path, prefix+"/manifest.json") {
		a.manifest(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, prefix+"/api/") {
		a.adminAPI(w, r, strings.TrimPrefix(r.URL.Path, prefix+"/api/"))
		return
	}
	http.NotFound(w, r)
}

func (a *app) adminPage(w http.ResponseWriter) {
	b, _ := webFS.ReadFile("web/admin.html")
	b = []byte(strings.ReplaceAll(string(b), "__CHATLET_WIDGET_VERSION__", a.widgetVersion))
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b)
}
func (a *app) widget(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w, r)
	b, _ := webFS.ReadFile("web/widget.js")
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Write(b)
}
func (a *app) manifest(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"name": "Chatlet", "short_name": "Chatlet", "start_url": "/" + a.adminPath + "/", "scope": "/" + a.adminPath + "/", "display": "standalone", "theme_color": "#2563eb"})
}

func (a *app) demo(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("site_token")
	if token == "" {
		http.Error(w, "missing site_token", http.StatusBadRequest)
		return
	}
	var exists int
	if a.db.QueryRow("SELECT 1 FROM sites WHERE site_token=?", token).Scan(&exists) != nil {
		http.Error(w, "invalid site_token", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Chatlet 用户端测试</title><style>body{font-family:system-ui;max-width:760px;margin:48px auto;padding:0 20px;color:#111827}code{background:#f3f4f6;padding:3px 6px;border-radius:4px}.hint{color:#6b7280}</style></head><body><h1>Chatlet 用户端测试</h1><p>这是访客端测试页面。点击右下角的在线咨询气泡发送消息。</p><p class="hint">站点 Token：<code>%s</code></p><script src="/w/widget.js?v=%s&site_token=%s" data-site-token="%s"></script></body></html>`, template.HTMLEscapeString(token), template.HTMLEscapeString(a.widgetVersion), template.HTMLEscapeString(token), template.HTMLEscapeString(token))
}

func (a *app) publicConfig(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w, r)
	token := r.URL.Query().Get("site_token")
	var id int64
	var name, welcome, cfg string
	err := a.db.QueryRow("SELECT id,name,welcome_msg,widget_config FROM sites WHERE site_token=?", token).Scan(&id, &name, &welcome, &cfg)
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	var config any
	if json.Unmarshal([]byte(cfg), &config) != nil {
		config = map[string]any{}
	}
	writeJSON(w, map[string]any{"id": id, "name": name, "welcome_msg": welcome, "widget_config": config})
}

func (a *app) publicCaptcha(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	a.writeCaptcha(w, true)
}

func (a *app) captchaImage(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	id := r.URL.Query().Get("id")
	imageType := r.URL.Query().Get("type")
	a.captchaMu.Lock()
	challenge, ok := a.captchaTokens[id]
	a.captchaMu.Unlock()
	if !ok || time.Now().After(challenge.expiresAt) {
		http.NotFound(w, r)
		return
	}
	image := challenge.masterImage
	if imageType == "tile" {
		image = challenge.tileImage
	}
	if len(image) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(image)
}

func (a *app) publicMessages(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == "POST" {
		a.createVisitorMessage(w, r)
		return
	}
	if r.Method == "GET" {
		a.readVisitorMessages(w, r)
		return
	}
	http.Error(w, "method not allowed", 405)
}
func (a *app) createVisitorMessage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SiteToken, VisitorToken, Content, Email, CaptchaID string
		CaptchaX, CaptchaY int
	}
	if !decode(r, &in) || strings.TrimSpace(in.Content) == "" || !validEmail(in.Email) {
		http.Error(w, "invalid payload", 400)
		return
	}
	in.Email = strings.TrimSpace(in.Email)
	if !a.verifyLoginCaptcha(in.CaptchaID, in.CaptchaX, in.CaptchaY) {
		http.Error(w, "captcha verification failed", http.StatusUnauthorized)
		return
	}
	var siteID int64
	if err := a.db.QueryRow("SELECT id FROM sites WHERE site_token=?", in.SiteToken).Scan(&siteID); err != nil {
		http.Error(w, "invalid site", 400)
		return
	}
	now := time.Now().Unix()
	token := in.VisitorToken
	var convID int64
	if token != "" {
		_ = a.db.QueryRow("SELECT id FROM conversations WHERE visitor_token=?", token).Scan(&convID)
	}
	tx, _ := a.db.Begin()
	if convID == 0 {
		token = randomString(48)
		res, err := tx.Exec("INSERT INTO conversations(site_id,visitor_token,visitor_email,visitor_ip,user_agent,last_message_at,created_at) VALUES(?,?,?,?,?,?,?)", siteID, token, in.Email, r.RemoteAddr, r.UserAgent(), now, now)
		if err != nil {
			tx.Rollback()
			http.Error(w, "failed", 500)
			return
		}
		convID, _ = res.LastInsertId()
	} else {
		_, _ = tx.Exec("UPDATE conversations SET visitor_email=?,last_message_at=?,unread_admin=unread_admin+1,status='open' WHERE id=?", in.Email, now, convID)
	}
	_, err := tx.Exec("INSERT INTO messages(conversation_id,sender_type,content,visitor_email,created_at) VALUES(?,?,?,?,?)", convID, "visitor", strings.TrimSpace(in.Content), in.Email, now)
	if err != nil {
		tx.Rollback()
		http.Error(w, "failed", 500)
		return
	}
	tx.Commit()
	a.scheduleAdminNotification(convID)
	writeJSON(w, map[string]any{"visitor_token": token, "conversation_id": convID})
}

func validEmail(email string) bool {
	email = strings.TrimSpace(email)
	at := strings.LastIndex(email, "@")
	return len(email) <= 320 && at > 0 && at < len(email)-1 && !strings.ContainsAny(email, " \t\r\n") && strings.Contains(email[at+1:], ".")
}
func (a *app) readVisitorMessages(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Visitor-Token")
	if token == "" {
		http.Error(w, "missing token", 401)
		return
	}
	after := r.URL.Query().Get("after_id")
	if after == "" {
		after = "0"
	}
	rows, err := a.db.Query("SELECT m.id,m.sender_type,m.content,m.visitor_email,m.created_at FROM messages m JOIN conversations c ON c.id=m.conversation_id WHERE c.visitor_token=? AND m.id>? ORDER BY m.id", token, after)
	if err != nil {
		http.Error(w, "failed", 500)
		return
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id int64
		var sender, content, email string
		var created int64
		rows.Scan(&id, &sender, &content, &email, &created)
		out = append(out, map[string]any{"id": id, "sender_type": sender, "content": content, "visitor_email": email, "created_at": created})
	}
	_, _ = a.db.Exec("UPDATE conversations SET last_visitor_seen=? WHERE visitor_token=?", time.Now().Unix(), token)
	writeJSON(w, out)
}
func (a *app) publicEmail(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w, r)
	if r.Method != "POST" {
		http.Error(w, "method not allowed", 405)
		return
	}
	var in struct{ Email string }
	if !decode(r, &in) || !strings.Contains(in.Email, "@") {
		http.Error(w, "invalid email", 400)
		return
	}
	_, err := a.db.Exec("UPDATE conversations SET visitor_email=? WHERE visitor_token=?", in.Email, r.Header.Get("X-Visitor-Token"))
	if err != nil {
		http.Error(w, "failed", 500)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *app) adminAPI(w http.ResponseWriter, r *http.Request, endpoint string) {
	if endpoint == "status" && r.Method == "GET" {
		writeJSON(w, map[string]any{"initialized": setting(a.db, "system.initialized") == "true", "authenticated": a.authenticated(r), "login_captcha_enabled": loginCaptchaEnabled(a.db)})
		return
	}
	if endpoint == "captcha" && r.Method == "GET" {
		a.generateLoginCaptcha(w)
		return
	}
	if endpoint == "init" && r.Method == "POST" {
		a.initAdmin(w, r)
		return
	}
	if endpoint == "login" && r.Method == "POST" {
		a.login(w, r)
		return
	}
	if endpoint == "logout" {
		a.logout(w, r)
		return
	}
	if !a.authenticated(r) {
		writeJSONStatus(w, 401, apiResponse{Error: "unauthorized"})
		return
	}
	switch {
	case endpoint == "sites" && r.Method == "GET":
		a.listSites(w)
	case endpoint == "sites" && r.Method == "POST":
		a.createSite(w, r)
	case endpoint == "sites" && r.Method == "DELETE":
		a.deleteSite(w, r)
	case endpoint == "conversations" && r.Method == "GET":
		a.listConversations(w)
	case strings.HasPrefix(endpoint, "conversations/") && strings.HasSuffix(endpoint, "/messages") && r.Method == "GET":
		a.listMessages(w, strings.TrimSuffix(strings.TrimPrefix(endpoint, "conversations/"), "/messages"))
	case strings.HasPrefix(endpoint, "conversations/") && strings.HasSuffix(endpoint, "/messages") && r.Method == "POST":
		a.reply(w, r, strings.TrimSuffix(strings.TrimPrefix(endpoint, "conversations/"), "/messages"))
	case strings.HasPrefix(endpoint, "conversations/") && r.Method == "PATCH":
		a.updateConversation(w, r, strings.TrimPrefix(endpoint, "conversations/"))
	case endpoint == "settings" && r.Method == "GET":
		a.listSettings(w)
	case endpoint == "settings" && r.Method == "PUT":
		a.updateSettings(w, r)
	case endpoint == "settings/test-email" && r.Method == "POST":
		a.testEmail(w, r)
	case endpoint == "database/tables" && r.Method == "GET":
		a.listDatabaseTables(w)
	case strings.HasPrefix(endpoint, "database/tables/") && r.Method == "GET":
		a.inspectDatabaseTable(w, r, strings.TrimPrefix(endpoint, "database/tables/"))
	default:
		http.NotFound(w, r)
	}
}

type databaseColumn struct {
	CID        int    `json:"cid"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	NotNull    bool   `json:"notnull"`
	Default    any    `json:"default"`
	PrimaryKey int    `json:"primary_key"`
	Comment    string `json:"comment"`
}

func (a *app) listDatabaseTables(w http.ResponseWriter) {
	rows, err := a.db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var name string
		if rows.Scan(&name) != nil {
			continue
		}
		var count int64
		quoted := quoteSQLiteIdentifier(name)
		if a.db.QueryRow("SELECT COUNT(*) FROM "+quoted).Scan(&count) != nil {
			count = 0
		}
		out = append(out, map[string]any{"name": name, "row_count": count})
	}
	writeJSON(w, out)
}

func (a *app) inspectDatabaseTable(w http.ResponseWriter, r *http.Request, encodedName string) {
	tableName, err := url.PathUnescape(encodedName)
	if err != nil || !a.databaseTableExists(tableName) {
		http.Error(w, "table not found", http.StatusNotFound)
		return
	}
	columns, primaryKey := a.databaseTableColumns(tableName)
	if len(columns) == 0 {
		http.Error(w, "table not found", http.StatusNotFound)
		return
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	pageSize := parsePositiveInt(r.URL.Query().Get("page_size"), 50)
	if pageSize > 200 {
		pageSize = 200
	}
	var total int64
	quoted := quoteSQLiteIdentifier(tableName)
	if a.db.QueryRow("SELECT COUNT(*) FROM "+quoted).Scan(&total) != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	order := "rowid"
	if primaryKey != "" {
		order = quoteSQLiteIdentifier(primaryKey)
	}
	rows, err := a.db.Query("SELECT * FROM "+quoted+" ORDER BY "+order+" DESC LIMIT ? OFFSET ?", pageSize, (page-1)*pageSize)
	if err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	columnNames, err := rows.Columns()
	if err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	var data []map[string]any
	for rows.Next() {
		values := make([]any, len(columnNames))
		pointers := make([]any, len(columnNames))
		for i := range values {
			pointers[i] = &values[i]
		}
		if rows.Scan(pointers...) != nil {
			continue
		}
		item := make(map[string]any, len(columnNames))
		for i, name := range columnNames {
			item[name] = databaseValue(values[i])
		}
		data = append(data, item)
	}
	writeJSON(w, map[string]any{
		"name":        tableName,
		"columns":     columns,
		"primary_key": primaryKey,
		"page":        page,
		"page_size":   pageSize,
		"total":       total,
		"rows":        data,
	})
}

func (a *app) databaseTableExists(name string) bool {
	var found string
	err := a.db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name=?", name).Scan(&found)
	return err == nil && found == name
}

func (a *app) databaseTableColumns(name string) ([]databaseColumn, string) {
	rows, err := a.db.Query("PRAGMA table_info(" + quoteSQLiteIdentifier(name) + ")")
	if err != nil {
		return nil, ""
	}
	defer rows.Close()
	var columns []databaseColumn
	primaryKey := ""
	for rows.Next() {
		var column databaseColumn
		var notNull int
		if rows.Scan(&column.CID, &column.Name, &column.Type, &notNull, &column.Default, &column.PrimaryKey) != nil {
			continue
		}
		column.NotNull = notNull != 0
		column.Comment = databaseColumnComment(name, column.Name)
		columns = append(columns, column)
		if column.PrimaryKey > 0 && primaryKey == "" {
			primaryKey = column.Name
		}
	}
	return columns, primaryKey
}

func databaseColumnComment(table, column string) string {
	comments := map[string]map[string]string{
		"settings":      {"key": "设置项名称", "value": "设置项值", "updated_at": "最后更新时间"},
		"sites":         {"id": "站点主键", "name": "站点名称", "site_token": "访客挂件访问令牌", "allowed_origins": "允许的来源域名", "welcome_msg": "访客端欢迎语", "widget_config": "挂件配置 JSON", "created_at": "创建时间"},
		"conversations": {"id": "会话主键", "site_id": "所属站点 ID", "visitor_token": "访客会话令牌", "visitor_email": "访客邮箱", "visitor_ip": "访客 IP 地址", "user_agent": "访客浏览器标识", "status": "会话状态", "unread_admin": "管理员未读消息数", "last_visitor_seen": "访客最后查看时间", "last_admin_mail_at": "最后一次管理员邮件时间", "last_message_at": "最后消息时间", "created_at": "创建时间"},
		"messages":      {"id": "消息主键", "conversation_id": "所属会话 ID", "sender_type": "发送者类型", "content": "消息正文", "visitor_email": "本条访客消息提交时的邮箱", "created_at": "创建时间"},
	}
	return comments[table][column]
}

func quoteSQLiteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func databaseValue(value any) any {
	if bytes, ok := value.([]byte); ok {
		return string(bytes)
	}
	return value
}

func parsePositiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}
func (a *app) initAdmin(w http.ResponseWriter, r *http.Request) {
	if setting(a.db, "system.initialized") == "true" {
		http.NotFound(w, r)
		return
	}
	var in struct{ Username, Password string }
	if !decode(r, &in) || len(in.Username) < 2 || len(in.Password) < 8 {
		http.Error(w, "username/password invalid", 400)
		return
	}
	setSetting(a.db, "system.admin_username", in.Username)
	pw, _ := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	setSetting(a.db, "system.admin_password_hash", string(pw))
	setSetting(a.db, "system.initialized", "true")
	writeJSON(w, map[string]bool{"ok": true})
}
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username, Password, CaptchaID string
		CaptchaX, CaptchaY            int
	}
	if !decode(r, &in) || in.Username != setting(a.db, "system.admin_username") || bcrypt.CompareHashAndPassword([]byte(setting(a.db, "system.admin_password_hash")), []byte(in.Password)) != nil {
		writeJSONStatus(w, http.StatusUnauthorized, apiResponse{Error: "用户名或密码错误"})
		return
	}
	if loginCaptchaEnabled(a.db) && !a.verifyLoginCaptcha(in.CaptchaID, in.CaptchaX, in.CaptchaY) {
		writeJSONStatus(w, http.StatusUnauthorized, apiResponse{Error: "验证码校验失败，请重新验证"})
		return
	}
	token := randomString(48)
	a.mu.Lock()
	a.sessions[token] = time.Now().Add(30 * 24 * time.Hour)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "chatlet_session", Value: token, HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/"})
	writeJSON(w, map[string]bool{"ok": true})
}

func loginCaptchaEnabled(db *sql.DB) bool {
	value := setting(db, "security.login_captcha_enabled")
	return value == "" || value == "true"
}

func (a *app) generateLoginCaptcha(w http.ResponseWriter) {
	if !loginCaptchaEnabled(a.db) {
		writeJSON(w, map[string]any{"enabled": false})
		return
	}
	a.writeCaptcha(w, false)
}

func (a *app) writeCaptcha(w http.ResponseWriter, publicImages bool) {
	data, err := a.captcha.Generate()
	if err != nil {
		http.Error(w, "captcha unavailable", http.StatusInternalServerError)
		return
	}
	master, err := data.GetMasterImage().ToBase64()
	if err != nil {
		http.Error(w, "captcha unavailable", http.StatusInternalServerError)
		return
	}
	tile, err := data.GetTileImage().ToBase64()
	if err != nil {
		http.Error(w, "captcha unavailable", http.StatusInternalServerError)
		return
	}
	masterBytes, err := decodeCaptchaImage(master)
	if err != nil {
		http.Error(w, "captcha unavailable", http.StatusInternalServerError)
		return
	}
	tileBytes, err := decodeCaptchaImage(tile)
	if err != nil {
		http.Error(w, "captcha unavailable", http.StatusInternalServerError)
		return
	}
	block := data.GetData()
	id := randomString(32)
	a.captchaMu.Lock()
	a.captchaTokens[id] = loginCaptcha{block: block, masterImage: masterBytes, tileImage: tileBytes, expiresAt: time.Now().Add(5 * time.Minute)}
	a.captchaMu.Unlock()
	masterSource, tileSource := master, tile
	if publicImages {
		masterSource = "/w/captcha/image?id=" + id + "&type=master"
		tileSource = "/w/captcha/image?id=" + id + "&type=tile"
	}
	writeJSON(w, map[string]any{
		"enabled": true, "captcha_id": id,
		"master_image": masterSource, "tile_image": tileSource,
		"image_width": 300, "image_height": 180,
		"tile_x": block.TileX, "tile_y": block.TileY,
		"tile_width": block.Width, "tile_height": block.Height,
	})
}

func decodeCaptchaImage(source string) ([]byte, error) {
	if comma := strings.IndexByte(source, ','); comma >= 0 {
		source = source[comma+1:]
	}
	return base64.StdEncoding.DecodeString(source)
}

func (a *app) verifyLoginCaptcha(id string, x, y int) bool {
	a.captchaMu.Lock()
	challenge, ok := a.captchaTokens[id]
	delete(a.captchaTokens, id)
	a.captchaMu.Unlock()
	if !ok || challenge.block == nil || time.Now().After(challenge.expiresAt) {
		return false
	}
	return slide.Validate(x, y, challenge.block.X, challenge.block.Y, 8)
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie("chatlet_session"); e == nil {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	writeJSON(w, map[string]bool{"ok": true})
}
func (a *app) authenticated(r *http.Request) bool {
	c, e := r.Cookie("chatlet_session")
	if e != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[c.Value]
	return ok && time.Now().Before(exp)
}
func (a *app) listSites(w http.ResponseWriter) {
	rows, _ := a.db.Query("SELECT id,name,site_token,allowed_origins,welcome_msg,widget_config,created_at FROM sites ORDER BY id DESC")
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, created int64
		var name, token, orig, welcome, cfg string
		rows.Scan(&id, &name, &token, &orig, &welcome, &cfg, &created)
		out = append(out, map[string]any{"id": id, "name": name, "site_token": token, "allowed_origins": orig, "welcome_msg": welcome, "widget_config": cfg, "created_at": created})
	}
	writeJSON(w, out)
}
func (a *app) createSite(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, AllowedOrigins, WelcomeMsg string }
	if !decode(r, &in) || in.Name == "" {
		http.Error(w, "invalid", 400)
		return
	}
	token := "site_" + randomString(16)
	if in.WelcomeMsg == "" {
		in.WelcomeMsg = "您好，请问有什么可以帮您？"
	}
	_, err := a.db.Exec("INSERT INTO sites(name,site_token,allowed_origins,welcome_msg,created_at) VALUES(?,?,?,?,?)", in.Name, token, coalesce(in.AllowedOrigins, "*"), in.WelcomeMsg, time.Now().Unix())
	if err != nil {
		http.Error(w, "failed", 500)
		return
	}
	writeJSON(w, map[string]string{"site_token": token})
}
func (a *app) deleteSite(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	if _, err := a.db.Exec("DELETE FROM sites WHERE id=?", id); err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *app) updateConversation(w http.ResponseWriter, r *http.Request, id string) {
	var in struct{ Status string }
	if !decode(r, &in) || (in.Status != "open" && in.Status != "closed") {
		http.Error(w, "invalid status", http.StatusBadRequest)
		return
	}
	if _, err := a.db.Exec("UPDATE conversations SET status=? WHERE id=?", in.Status, id); err != nil {
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *app) listConversations(w http.ResponseWriter) {
	rows, _ := a.db.Query("SELECT c.id,c.site_id,s.name,c.visitor_email,c.status,c.unread_admin,c.last_message_at,c.created_at FROM conversations c JOIN sites s ON s.id=c.site_id ORDER BY c.last_message_at DESC")
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, siteID, unread, last, created int64
		var site, email, status string
		rows.Scan(&id, &siteID, &site, &email, &status, &unread, &last, &created)
		out = append(out, map[string]any{"id": id, "site_id": siteID, "site_name": site, "visitor_email": email, "status": status, "unread_admin": unread, "last_message_at": last, "created_at": created})
	}
	writeJSON(w, out)
}
func (a *app) listMessages(w http.ResponseWriter, id string) {
	rows, err := a.db.Query("SELECT id,sender_type,content,visitor_email,created_at FROM messages WHERE conversation_id=? ORDER BY id", id)
	if err != nil {
		http.Error(w, "failed", 500)
		return
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var mid, created int64
		var sender, content, email string
		rows.Scan(&mid, &sender, &content, &email, &created)
		out = append(out, map[string]any{"id": mid, "sender_type": sender, "content": content, "visitor_email": email, "created_at": created})
	}
	_, _ = a.db.Exec("UPDATE conversations SET unread_admin=0 WHERE id=?", id)
	writeJSON(w, out)
}
func (a *app) reply(w http.ResponseWriter, r *http.Request, id string) {
	var in struct{ Content string }
	if !decode(r, &in) || strings.TrimSpace(in.Content) == "" {
		http.Error(w, "invalid", 400)
		return
	}
	now := time.Now().Unix()
	_, err := a.db.Exec("INSERT INTO messages(conversation_id,sender_type,content,visitor_email,created_at) VALUES(?,?,?,?,?)", id, "admin", strings.TrimSpace(in.Content), "", now)
	if err != nil {
		http.Error(w, "failed", 500)
		return
	}
	_, _ = a.db.Exec("UPDATE conversations SET last_message_at=? WHERE id=?", now, id)
	a.scheduleVisitorNotification(id)
	writeJSON(w, map[string]bool{"ok": true})
}
func (a *app) testEmail(w http.ResponseWriter, r *http.Request) {
	to := setting(a.db, "notify.admin_email_to")
	var in struct{ To string }
	if decode(r, &in) && strings.Contains(in.To, "@") {
		to = in.To
	}
	if to == "" {
		http.Error(w, "missing recipient", http.StatusBadRequest)
		return
	}
	if err := a.sendEmail(to, "Chatlet 测试邮件", "Chatlet SMTP 配置测试成功。"); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *app) scheduleAdminNotification(conversationID int64) {
	if setting(a.db, "notify.admin_email_enabled") != "true" {
		return
	}
	wait := settingInt(a.db, "notify.admin_merge_wait_sec", 15)
	time.AfterFunc(time.Duration(wait)*time.Second, func() {
		var lastMail int64
		if a.db.QueryRow("SELECT last_admin_mail_at FROM conversations WHERE id=?", conversationID).Scan(&lastMail) != nil {
			return
		}
		cooldown := settingInt(a.db, "notify.admin_cooldown_sec", 300)
		if time.Now().Unix()-lastMail < int64(cooldown) {
			return
		}
		var site, body string
		if a.db.QueryRow(`SELECT s.name, group_concat(m.content, char(10)) FROM messages m JOIN conversations c ON c.id=m.conversation_id JOIN sites s ON s.id=c.site_id WHERE c.id=? AND m.sender_type='visitor' AND m.created_at>?`, conversationID, lastMail).Scan(&site, &body) != nil || body == "" {
			return
		}
		to := setting(a.db, "notify.admin_email_to")
		if to == "" {
			return
		}
		if a.sendEmail(to, "Chatlet 新访客消息 - "+site, body) == nil {
			_, _ = a.db.Exec("UPDATE conversations SET last_admin_mail_at=? WHERE id=?", time.Now().Unix(), conversationID)
		}
	})
}

func (a *app) scheduleVisitorNotification(conversationID string) {
	if setting(a.db, "notify.visitor_email_enabled") != "true" {
		return
	}
	wait := settingInt(a.db, "notify.visitor_merge_wait_sec", 20)
	time.AfterFunc(time.Duration(wait)*time.Second, func() {
		var email, body string
		if a.db.QueryRow(`SELECT c.visitor_email, group_concat(m.content, char(10)) FROM conversations c JOIN messages m ON m.conversation_id=c.id WHERE c.id=? AND m.sender_type='admin' AND c.last_visitor_seen < m.created_at GROUP BY c.visitor_email`, conversationID).Scan(&email, &body) != nil || !strings.Contains(email, "@") || body == "" {
			return
		}
		_, _ = a.db.Exec("UPDATE conversations SET last_visitor_seen=? WHERE id=?", time.Now().Unix(), conversationID)
		_ = a.sendEmail(email, "Chatlet 客服回复", body)
	})
}

func (a *app) sendEmail(to, subject, body string) error {
	host := setting(a.db, "smtp.host")
	port := setting(a.db, "smtp.port")
	user := setting(a.db, "smtp.username")
	pass := setting(a.db, "smtp.password")
	from := setting(a.db, "smtp.from_email")
	if host == "" || from == "" {
		return fmt.Errorf("SMTP 配置不完整")
	}
	if port == "" {
		port = "587"
	}
	addr := host + ":" + port
	auth := smtp.PlainAuth("", user, pass, host)
	msg := []byte("From: " + from + "\r\nTo: " + to + "\r\nSubject: " + subject + "\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body + "\r\n")
	if port != "465" {
		return smtp.SendMail(addr, auth, from, []string{to}, msg)
	}
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: host})
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err = client.Auth(auth); err != nil {
		return err
	}
	if err = client.Mail(from); err != nil {
		return err
	}
	if err = client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write(msg); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func settingInt(db *sql.DB, key string, fallback int) int {
	n, err := strconv.Atoi(setting(db, key))
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func (a *app) listSettings(w http.ResponseWriter) {
	rows, _ := a.db.Query("SELECT key,value FROM settings ORDER BY key")
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		out[k] = v
	}
	if out["security.login_captcha_enabled"] == "" {
		out["security.login_captcha_enabled"] = "true"
	}
	writeJSON(w, out)
}
func (a *app) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if !decode(r, &in) {
		http.Error(w, "invalid", 400)
		return
	}
	for k, v := range in {
		if strings.HasPrefix(k, "system.admin_path") || k == "system.admin_password_hash" {
			continue
		}
		setSetting(a.db, k, v)
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func setting(db *sql.DB, k string) string {
	var v string
	if db.QueryRow("SELECT value FROM settings WHERE key=?", k).Scan(&v) != nil {
		return ""
	}
	return v
}
func setSetting(db *sql.DB, k, v string) {
	_, _ = db.Exec("INSERT INTO settings(key,value,updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at", k, v, time.Now().Unix())
}
func randomString(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)[:n]
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func decode(r *http.Request, v any) bool {
	b, e := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	return e == nil && json.Unmarshal(b, v) == nil
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	writeJSON(w, v)
}
func publicHeaders(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Visitor-Token")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	}
}
func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/w/") && r.Method == "OPTIONS" {
			publicHeaders(w, r)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func coalesce(a, b string) string {
	if a == "" {
		return b
	}
	return a
}
