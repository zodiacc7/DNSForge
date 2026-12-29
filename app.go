package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"dnsforge/core"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the Wails binding layer: thin methods over core.Manager.
type App struct {
	ctx         context.Context
	mgr         *core.Manager
	dataDir     string
	profilesDir string
	startupErr  string
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	base := userDataDir()
	a.dataDir = filepath.Join(base, "data")
	a.profilesDir = filepath.Join(base, "profiles")
	if err := os.MkdirAll(a.dataDir, 0o700); err != nil {
		a.startupErr = err.Error()
		return
	}
	if err := os.MkdirAll(a.profilesDir, 0o700); err != nil {
		a.startupErr = err.Error()
		return
	}
	a.mgr = core.NewManager(a.profilesDir, a.dataDir)
}

func (a *App) shutdown(ctx context.Context) {
	if a.mgr != nil {
		a.mgr.Shutdown()
	}
}

func userDataDir() string {
	exe, err := os.Executable()
	if err == nil {
		return filepath.Join(filepath.Dir(exe), "DNSForge_Data")
	}
	wd, _ := os.Getwd()
	return filepath.Join(wd, "DNSForge_Data")
}

type Result struct {
	OK  bool   `json:"ok"`
	Msg string `json:"msg"`
}

func res(ok bool, msg string) Result { return Result{OK: ok, Msg: msg} }

// ------------------------------ bindings ------------------------------

func (a *App) GetState() core.State {
	if a.mgr == nil {
		return core.State{Mode: "idle", Detail: a.startupErr, Version: core.Version}
	}
	state := a.mgr.State()
	settings, settingsErr := core.LoadSettingsChecked(a.dataDir)
	if settingsErr != nil {
		state.Detail = "settings error: " + settingsErr.Error()
	} else {
		state.Settings = settings
	}
	state.Settings = redactSettings(state.Settings)
	return state
}

func (a *App) StartTest() Result {
	if a.mgr == nil {
		return res(false, "not ready")
	}
	ok, msg := a.mgr.StartTest(nil)
	return res(ok, msg)
}

func (a *App) TestServer(name string) Result {
	if a.mgr == nil {
		return res(false, "not ready")
	}
	name = core.SafeName(name)
	if name == "" {
		return res(false, "invalid server name")
	}
	ok, msg := a.mgr.StartTest([]string{name})
	return res(ok, msg)
}

func (a *App) ConnectBest() Result {
	if a.mgr == nil {
		return res(false, "not ready")
	}
	ok, msg := a.mgr.Connect("best", 1)
	return res(ok, msg)
}

func (a *App) ConnectMulti(count int) Result {
	if count < 1 {
		count = 2
	}
	if a.mgr == nil {
		return res(false, "not ready")
	}
	ok, msg := a.mgr.Connect("multi", count)
	return res(ok, msg)
}

func (a *App) DisconnectAll() Result {
	if a.mgr == nil {
		return res(true, "stopped")
	}
	cancelled := a.mgr.StopAll()
	if cancelled {
		return res(true, "test cancelled, everything stopped")
	}
	return res(true, "stopped")
}

func (a *App) CreateServer(p map[string]any) Result {
	if a.mgr == nil {
		return res(false, a.startupErr)
	}
	if !a.mgr.CanCreateProfile() {
		return res(false, "stop Smart Test before creating a server")
	}
	ok, msg := core.CreateServer(a.profilesDir, a.dataDir, p)
	return res(ok, msg)
}

func (a *App) UpdateServer(p map[string]any) Result {
	if a.mgr == nil {
		return res(false, a.startupErr)
	}
	rawName, _ := p["name"].(string)
	name := core.SafeName(rawName)
	if !a.mgr.CanModifyServer(name) {
		return res(false, "stop the server before editing its profile")
	}
	ok, msg := core.UpdateServer(a.profilesDir, a.dataDir, p)
	return res(ok, msg)
}

func (a *App) DeleteServer(name string) Result {
	if a.mgr == nil {
		return res(false, a.startupErr)
	}
	if !a.mgr.BeginDeleteServer(name) {
		return res(false, "stop Smart Test or connection before deleting a server")
	}
	defer a.mgr.EndDelete()
	ok, msg := core.DeleteServer(a.profilesDir, name)
	return res(ok, msg)
}

// DeleteAllServers removes every profile after stopping any running operation.
func (a *App) DeleteAllServers() Result {
	if a.mgr == nil {
		return res(false, a.startupErr)
	}
	a.mgr.BeginDeleteAll()
	defer a.mgr.EndDelete()
	entries, err := os.ReadDir(a.profilesDir)
	if err != nil && !os.IsNotExist(err) {
		return res(false, err.Error())
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if err := os.RemoveAll(filepath.Join(a.profilesDir, entry.Name())); err != nil {
				return res(false, err.Error())
			}
		}
	}
	return res(true, "all servers deleted")
}

// GetServerDetail returns editable profile fields without exposing the stored key.
func (a *App) GetServerDetail(name string) map[string]any {
	sv := core.GetServer(a.profilesDir, a.dataDir, name)
	if sv == nil {
		return map[string]any{"error": "no such server"}
	}
	raw, err := os.ReadFile(sv.ConfigPath)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	cfg, parseErr := core.TOMLParseChecked(string(raw))
	if parseErr != nil {
		return map[string]any{"error": parseErr.Error()}
	}
	meta := map[string]any{}
	if b, err := os.ReadFile(filepath.Join(sv.Dir, "server.json")); err == nil {
		if err := jsonUnmarshal(b, &meta); err != nil {
			return map[string]any{"error": err.Error()}
		}
	} else if !os.IsNotExist(err) {
		return map[string]any{"error": err.Error()}
	}
	extra, _ := meta["extra_overrides"].(map[string]any)
	resText := ""
	if sv.ResolversFile != "" {
		b, err := os.ReadFile(sv.ResolversFile)
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		resText = string(b)
	}
	return map[string]any{
		"name": name, "engine": sv.Engine,
		"domains":        sv.Domains,
		"method":         cfg["DATA_ENCRYPTION_METHOD"],
		"overrides":      extra,
		"resolvers_text": resText,
		"resolver_set":   sv.ResolverSet,
	}
}

func (a *App) SelectEngineBinary(engine string) map[string]any {
	if _, ok := core.LoadEngines(a.dataDir)[engine]; !ok {
		return map[string]any{"ok": false, "error": "unknown engine"}
	}
	pattern := "*"
	if runtime.GOOS == "windows" {
		pattern = "*.exe"
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:   "Select " + engine + " executable",
		Filters: []wailsruntime.FileFilter{{DisplayName: "Executable", Pattern: pattern}},
	})
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	if path == "" {
		return map[string]any{"ok": false, "cancelled": true}
	}
	return a.SaveEngineBinary(engine, path)
}

func (a *App) SaveEngineBinary(engine, binary string) map[string]any {
	if binary != "" {
		st, err := os.Stat(binary)
		if err != nil {
			return map[string]any{"ok": false, "error": err.Error()}
		}
		if !st.Mode().IsRegular() {
			return map[string]any{"ok": false, "error": "engine path must be a regular file"}
		}
		if runtime.GOOS == "windows" && strings.ToLower(filepath.Ext(binary)) != ".exe" {
			return map[string]any{"ok": false, "error": "Windows engine executable must have an .exe extension"}
		}
		if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
			return map[string]any{"ok": false, "error": "engine file is not executable"}
		}
		if abs, err := filepath.Abs(binary); err == nil {
			binary = abs
		}
	}
	engines, err := core.SaveEngineChecked(a.dataDir, engine, map[string]any{"binary": binary})
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "engines": engines}
}

func (a *App) GetTemplate(engine string) map[string]any {
	tpl, err := core.GetTemplate(a.dataDir, engine)
	return map[string]any{"ok": err == nil, "template": tpl, "error": errStr(err)}
}

func (a *App) SaveTemplate(engine, template string) Result {
	err := core.SaveTemplate(a.dataDir, engine, template)
	if err != nil {
		return res(false, err.Error())
	}
	return res(true, "template saved")
}

func redactSettings(settings map[string]any) map[string]any {
	if settings == nil {
		return nil
	}
	out := make(map[string]any, len(settings)+1)
	for k, v := range settings {
		out[k] = v
	}
	user, _ := out["socks_user"].(string)
	pass, _ := out["socks_pass"].(string)
	out["socks_auth_enabled"] = user != "" && pass != ""
	out["socks_pass"] = ""
	return out
}

func (a *App) SaveSettings(updates map[string]any) map[string]any {
	settings, err := core.SaveSettingsChecked(a.dataDir, updates)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error(), "settings": redactSettings(settings)}
	}
	return map[string]any{"ok": true, "settings": redactSettings(settings)}
}

// ImportProfiles creates profiles from pasted share links or domain/key pairs.
func (a *App) ImportProfiles(text, engine string) Result {
	if a.mgr == nil {
		return res(false, "not ready")
	}
	if !a.mgr.CanCreateProfile() {
		return res(false, "stop Smart Test or connection before importing servers")
	}
	ok, msg := core.ImportShareLinks(a.profilesDir, a.dataDir, text, engine)
	return res(ok, msg)
}

func (a *App) GetResolverSets() []map[string]string {
	dir := filepath.Join(a.dataDir, "resolver-sets")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []map[string]string{}
	}
	out := []map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".txt" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".txt")
		b, _ := os.ReadFile(filepath.Join(dir, entry.Name()))
		out = append(out, map[string]string{"name": name, "text": string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"] < out[j]["name"] })
	return out
}

func (a *App) SaveResolverSet(name, text string) Result {
	name = core.SafeName(name)
	if name == "" {
		return res(false, "invalid resolver set name")
	}
	if strings.TrimSpace(text) == "" {
		return res(false, "resolver set cannot be empty")
	}
	dir := filepath.Join(a.dataDir, "resolver-sets")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return res(false, err.Error())
	}
	if err := core.WriteFileAtomic(filepath.Join(dir, name+".txt"), []byte(strings.TrimSpace(text)+"\n"), 0o600); err != nil {
		return res(false, err.Error())
	}
	return res(true, "resolver set saved")
}

func (a *App) DeleteResolverSet(name string) Result {
	name = core.SafeName(name)
	if name == "" {
		return res(false, "invalid resolver set name")
	}
	for _, server := range core.ListServers(a.profilesDir, a.dataDir) {
		if server.ResolverSet == name {
			return res(false, "resolver set is assigned to server: "+server.Name)
		}
	}
	path := filepath.Join(a.dataDir, "resolver-sets", name+".txt")
	if err := os.Remove(path); err != nil {
		return res(false, err.Error())
	}
	return res(true, "resolver set deleted")
}

func (a *App) GetResolvers() string {
	if a.profilesDir == "" {
		return ""
	}
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(a.profilesDir), "resolvers.txt"))
	return string(b)
}

func (a *App) SaveResolvers(text string) Result {
	if a.profilesDir == "" {
		return res(false, "not ready")
	}
	path := filepath.Join(filepath.Dir(a.profilesDir), "resolvers.txt")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return res(false, err.Error())
	}
	if err := core.WriteFileAtomic(path, []byte(text), 0o600); err != nil {
		return res(false, err.Error())
	}
	return res(true, "resolvers saved")
}

func tailFile(path string, limit int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	start := st.Size() - limit
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, 0); err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return ""
	}
	return string(b)
}

func (a *App) GetLog(name string) string {
	sv := core.GetServer(a.profilesDir, a.dataDir, name)
	if sv == nil {
		return ""
	}
	var out strings.Builder
	for _, file := range []string{"launcher.log", "client.log"} {
		content := tailFile(filepath.Join(sv.Dir, "run", file), 16000)
		if content != "" {
			out.WriteString("===== " + file + " =====\n")
			out.WriteString(content)
			out.WriteString("\n\n")
		}
	}
	return out.String()
}

func (a *App) GetAllLogs() string {
	servers := core.ListServers(a.profilesDir, a.dataDir)
	var out strings.Builder
	for _, sv := range servers {
		for _, file := range []string{"launcher.log", "client.log"} {
			content := tailFile(filepath.Join(sv.Dir, "run", file), 12000)
			if content == "" {
				continue
			}
			out.WriteString("===== " + sv.Name + " / " + file + " =====\n")
			out.WriteString(content)
			out.WriteString("\n\n")
		}
	}
	if out.Len() == 0 {
		return ""
	}
	s := out.String()
	if len(s) > 200000 {
		s = s[len(s)-200000:]
	}
	return s
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
