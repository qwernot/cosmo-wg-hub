package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	ddnsconf "wghub/internal/ddnsengine/config"
	ddnsdns "wghub/internal/ddnsengine/dns"
	ddnsutil "wghub/internal/ddnsengine/util"
	"wghub/internal/store"
)

const settingDDNSConfigEnc = "ddns_config_enc"

// DDNSProviderMeta 描述一个受支持的 DNS 服务商及界面表单提示。
type DDNSProviderMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	IDLabel     string `json:"id_label"`
	SecretLabel string `json:"secret_label"`
	NeedsID     bool   `json:"needs_id"`
	NeedsExt    bool   `json:"needs_ext,omitempty"`
	ExtLabel    string `json:"ext_label,omitempty"`
	Tip         string `json:"tip,omitempty"`
}

// DDNSProviders 返回受支持的 DNS 服务商清单。
func DDNSProviders() []DDNSProviderMeta {
	return []DDNSProviderMeta{
		{ID: "alidns", Name: "阿里云 (AliDNS)", IDLabel: "AccessKey ID", SecretLabel: "AccessKey Secret", NeedsID: true, Tip: "阿里云控制台 RAM 访问控制创建 AccessKey"},
		{ID: "tencentcloud", Name: "腾讯云 (DNSPod / EdgeOne)", IDLabel: "SecretId", SecretLabel: "SecretKey", NeedsID: true, Tip: "腾讯云 API 密钥管理中创建 SecretId / SecretKey"},
		{ID: "dnspod", Name: "DNSPod (Token)", IDLabel: "ID", SecretLabel: "Token", NeedsID: true, Tip: "DNSPod 控制台创建 DNSPod Token"},
		{ID: "cloudflare", Name: "Cloudflare", IDLabel: "", SecretLabel: "API Token", NeedsID: false, Tip: "使用拥有 Zone.DNS 编辑权限的 API Token"},
		{ID: "huaweicloud", Name: "华为云 DNS", IDLabel: "Access Key Id", SecretLabel: "Secret Access Key", NeedsID: true},
		{ID: "baiducloud", Name: "百度云 DNS", IDLabel: "AccessKey ID", SecretLabel: "AccessKey Secret", NeedsID: true},
		{ID: "aliesa", Name: "阿里云 ESA", IDLabel: "AccessKey ID", SecretLabel: "AccessKey Secret", NeedsID: true},
		{ID: "edgeone", Name: "腾讯云 EdgeOne", IDLabel: "SecretId", SecretLabel: "SecretKey", NeedsID: true},
		{ID: "trafficroute", Name: "火山引擎 (TrafficRoute)", IDLabel: "AccessKey ID", SecretLabel: "SecretAccessKey", NeedsID: true},
		{ID: "dnsla", Name: "DNSLA", IDLabel: "API ID", SecretLabel: "API 密钥", NeedsID: true},
		{ID: "porkbun", Name: "Porkbun", IDLabel: "API Key", SecretLabel: "Secret API Key", NeedsID: true},
		{ID: "dynv6", Name: "Dynv6", IDLabel: "", SecretLabel: "HTTP Token", NeedsID: false},
		{ID: "godaddy", Name: "GoDaddy", IDLabel: "Key", SecretLabel: "Secret", NeedsID: true},
		{ID: "namecheap", Name: "Namecheap", IDLabel: "", SecretLabel: "Dynamic DNS Password", NeedsID: false},
		{ID: "namesilo", Name: "NameSilo", IDLabel: "", SecretLabel: "API Key", NeedsID: false},
		{ID: "name_com", Name: "Name.com", IDLabel: "Username", SecretLabel: "API Token", NeedsID: true},
		{ID: "vercel", Name: "Vercel", IDLabel: "", SecretLabel: "Bearer Token", NeedsID: false, NeedsExt: true, ExtLabel: "Team ID (可选)"},
		{ID: "gcore", Name: "Gcore", IDLabel: "", SecretLabel: "API Token", NeedsID: false},
		{ID: "dynadot", Name: "Dynadot", IDLabel: "", SecretLabel: "API Password", NeedsID: false},
		{ID: "spaceship", Name: "Spaceship", IDLabel: "API Key", SecretLabel: "API Secret", NeedsID: true},
		{ID: "cloudns", Name: "ClouDNS", IDLabel: "Auth ID", SecretLabel: "Auth Password", NeedsID: true},
		{ID: "desec", Name: "deSEC", IDLabel: "", SecretLabel: "API Token", NeedsID: false},
		{ID: "nsone", Name: "NS1", IDLabel: "", SecretLabel: "API Key", NeedsID: false},
		{ID: "rainyun", Name: "雨云 (RainYun)", IDLabel: "", SecretLabel: "API Key", NeedsID: false},
		{ID: "nowcn", Name: "时代互联 (Now.cn)", IDLabel: "Auth UserID", SecretLabel: "API Key", NeedsID: true},
		{ID: "eranet", Name: "Eranet", IDLabel: "Auth ID", SecretLabel: "Auth Key", NeedsID: true},
		{ID: "callback", Name: "自定义回调 (Callback)", IDLabel: "回调 URL", SecretLabel: "请求体 / Secret", NeedsID: true, Tip: "支持 #{ip}、#{domain}、#{recordType} 变量"},
	}
}

// DDNSProfile 是单条 DDNS 任务配置。
type DDNSProfile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"`
	IDKey    string `json:"id_key"`
	Secret   string `json:"secret,omitempty"`
	// HasSecret 仅响应时返回，提示前端是否已保存密钥（前端留空提交表示保持原值）。
	HasSecret bool   `json:"has_secret,omitempty"`
	ExtParam  string `json:"ext_param,omitempty"`
	TTL       string `json:"ttl,omitempty"`

	IPv4Enable       bool     `json:"ipv4_enable"`
	IPv4GetType      string   `json:"ipv4_get_type"` // url / netInterface / cmd
	IPv4URL          string   `json:"ipv4_url"`
	IPv4NetInterface string   `json:"ipv4_net_interface"`
	IPv4Cmd          string   `json:"ipv4_cmd"`
	IPv4Domains      []string `json:"ipv4_domains"`

	IPv6Enable       bool     `json:"ipv6_enable"`
	IPv6GetType      string   `json:"ipv6_get_type"` // url / netInterface / cmd
	IPv6URL          string   `json:"ipv6_url"`
	IPv6NetInterface string   `json:"ipv6_net_interface"`
	IPv6Reg          string   `json:"ipv6_reg"`
	IPv6Cmd          string   `json:"ipv6_cmd"`
	IPv6Domains      []string `json:"ipv6_domains"`
}

// DDNSConfig 是完整的 DDNS 设置。
type DDNSConfig struct {
	Enabled     bool          `json:"enabled"`
	IntervalSec int           `json:"interval_sec"`
	Profiles    []DDNSProfile `json:"profiles"`
}

// DDNSProfileStatus 是单条任务的最近运行状态。
type DDNSProfileStatus struct {
	ProfileID   string     `json:"profile_id"`
	Name        string     `json:"name"`
	Provider    string     `json:"provider"`
	Enabled     bool       `json:"enabled"`
	IPv4Addr    string     `json:"ipv4_addr,omitempty"`
	IPv4Status  string     `json:"ipv4_status"` // updated / unchanged / failed / disabled / pending
	IPv4Domains []string   `json:"ipv4_domains,omitempty"`
	IPv6Addr    string     `json:"ipv6_addr,omitempty"`
	IPv6Status  string     `json:"ipv6_status"`
	IPv6Domains []string   `json:"ipv6_domains,omitempty"`
	LastRunAt   *time.Time `json:"last_run_at,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
}

// DDNSLogEntry 是单条 DDNS 运行日志。
type DDNSLogEntry struct {
	Time    time.Time `json:"time"`
	Profile string    `json:"profile"`
	Level   string    `json:"level"` // info / ok / error
	Message string    `json:"message"`
}

// DDNSNetInterface 描述本机可用于 DDNS 采样的网卡。
type DDNSNetInterface struct {
	Name    string   `json:"name"`
	Address []string `json:"address"`
}

// DDNSOverview 返回给前端的 DDNS 完整视图。
type DDNSOverview struct {
	Config        DDNSConfig          `json:"config"`
	Statuses      []DDNSProfileStatus `json:"statuses"`
	Logs          []DDNSLogEntry      `json:"logs"`
	Providers     []DDNSProviderMeta  `json:"providers"`
	NetInterfaces struct {
		IPv4 []DDNSNetInterface `json:"ipv4"`
		IPv6 []DDNSNetInterface `json:"ipv6"`
	} `json:"net_interfaces"`
	Running bool `json:"running"`
}

// DDNSManager 管理内置 DDNS 调度与状态。
type DDNSManager struct {
	st  *store.Store
	log *slog.Logger

	mu       sync.Mutex
	caches   map[string]*[2]ddnsutil.IpCache
	statuses map[string]DDNSProfileStatus
	logs     []DDNSLogEntry
	running  bool
	wakeCh   chan struct{}
}

// NewDDNSManager 创建 DDNS 管理器。
func NewDDNSManager(st *store.Store, logger *slog.Logger) *DDNSManager {
	if logger == nil {
		logger = slog.Default()
	}
	return &DDNSManager{
		st:       st,
		log:      logger,
		caches:   map[string]*[2]ddnsutil.IpCache{},
		statuses: map[string]DDNSProfileStatus{},
		logs:     make([]DDNSLogEntry, 0, 100),
		wakeCh:   make(chan struct{}, 1),
	}
}

func defaultDDNSConfig() DDNSConfig {
	return DDNSConfig{
		Enabled:     false,
		IntervalSec: 300,
		Profiles:    []DDNSProfile{},
	}
}

// LoadConfig 从加密设置读取 DDNS 配置。
func (m *DDNSManager) LoadConfig(ctx context.Context) (DDNSConfig, error) {
	raw, err := m.st.GetEncryptedSetting(ctx, settingDDNSConfigEnc)
	if err != nil {
		return defaultDDNSConfig(), err
	}
	if strings.TrimSpace(raw) == "" {
		return defaultDDNSConfig(), nil
	}
	var cfg DDNSConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return defaultDDNSConfig(), err
	}
	if cfg.IntervalSec < 30 {
		cfg.IntervalSec = 300
	}
	if cfg.Profiles == nil {
		cfg.Profiles = []DDNSProfile{}
	}
	return cfg, nil
}

// SaveConfig 保存 DDNS 配置（对前端留空的 secret 自动保留已存密钥）。
func (m *DDNSManager) SaveConfig(ctx context.Context, in DDNSConfig) (DDNSConfig, error) {
	if in.IntervalSec < 30 {
		in.IntervalSec = 30
	}
	if in.IntervalSec > 86400 {
		in.IntervalSec = 86400
	}
	oldCfg, _ := m.LoadConfig(ctx)
	oldSecrets := map[string]string{}
	for _, p := range oldCfg.Profiles {
		if p.ID != "" {
			oldSecrets[p.ID] = p.Secret
		}
	}

	validProviders := map[string]bool{}
	for _, pm := range DDNSProviders() {
		validProviders[pm.ID] = true
	}

	cleanProfiles := make([]DDNSProfile, 0, len(in.Profiles))
	for i, p := range in.Profiles {
		p.ID = strings.TrimSpace(p.ID)
		if p.ID == "" {
			p.ID = newDDNSID()
		}
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			p.Name = fmt.Sprintf("DDNS 任务 %d", i+1)
		}
		p.Provider = strings.TrimSpace(p.Provider)
		if !validProviders[p.Provider] {
			return DDNSConfig{}, fmt.Errorf("不支持的 DNS 服务商：%s", p.Provider)
		}
		p.IDKey = strings.TrimSpace(p.IDKey)
		p.Secret = strings.TrimSpace(p.Secret)
		if p.Secret == "" {
			if prev, ok := oldSecrets[p.ID]; ok {
				p.Secret = prev
			}
		}
		p.HasSecret = false // 不落盘，响应时动态设置
		p.ExtParam = strings.TrimSpace(p.ExtParam)
		p.TTL = strings.TrimSpace(p.TTL)
		if p.IPv4GetType == "" {
			p.IPv4GetType = "url"
		}
		if p.IPv4URL == "" {
			p.IPv4URL = "https://myip.ipip.net, https://ddns.oray.com/checkip, https://ip.3322.net"
		}
		if p.IPv6GetType == "" {
			p.IPv6GetType = "url"
		}
		if p.IPv6URL == "" {
			p.IPv6URL = "https://speed.neu6.edu.cn/getIP.php, https://v6.ident.me, https://6.ipw.cn"
		}
		p.IPv4Domains = cleanDomains(p.IPv4Domains)
		p.IPv6Domains = cleanDomains(p.IPv6Domains)
		cleanProfiles = append(cleanProfiles, p)
	}
	in.Profiles = cleanProfiles

	raw, err := json.Marshal(in)
	if err != nil {
		return DDNSConfig{}, err
	}
	if err := m.st.SetEncryptedSetting(ctx, settingDDNSConfigEnc, string(raw)); err != nil {
		return DDNSConfig{}, err
	}

	// 清除旧缓存并唤醒调度器
	m.mu.Lock()
	m.caches = map[string]*[2]ddnsutil.IpCache{}
	m.mu.Unlock()
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}

	return maskDDNSConfig(in), nil
}

// Overview 返回脱敏配置、状态、日志、服务商与网卡清单。
func (m *DDNSManager) Overview(ctx context.Context) (*DDNSOverview, error) {
	cfg, err := m.LoadConfig(ctx)
	if err != nil {
		return nil, err
	}
	out := &DDNSOverview{
		Config:    maskDDNSConfig(cfg),
		Statuses:  make([]DDNSProfileStatus, 0, len(cfg.Profiles)),
		Providers: DDNSProviders(),
	}

	m.mu.Lock()
	out.Running = m.running
	out.Logs = append([]DDNSLogEntry(nil), m.logs...)
	for _, p := range cfg.Profiles {
		if st, ok := m.statuses[p.ID]; ok {
			st.Name = p.Name
			st.Provider = p.Provider
			st.Enabled = p.Enabled
			out.Statuses = append(out.Statuses, st)
		} else {
			v4 := "disabled"
			if p.IPv4Enable {
				v4 = "pending"
			}
			v6 := "disabled"
			if p.IPv6Enable {
				v6 = "pending"
			}
			out.Statuses = append(out.Statuses, DDNSProfileStatus{
				ProfileID:   p.ID,
				Name:        p.Name,
				Provider:    p.Provider,
				Enabled:     p.Enabled,
				IPv4Status:  v4,
				IPv4Domains: p.IPv4Domains,
				IPv6Status:  v6,
				IPv6Domains: p.IPv6Domains,
			})
		}
	}
	m.mu.Unlock()

	if v4Ifs, v6Ifs, err := ddnsconf.GetNetInterface(); err == nil {
		for _, nif := range v4Ifs {
			out.NetInterfaces.IPv4 = append(out.NetInterfaces.IPv4, DDNSNetInterface{Name: nif.Name, Address: nif.Address})
		}
		for _, nif := range v6Ifs {
			out.NetInterfaces.IPv6 = append(out.NetInterfaces.IPv6, DDNSNetInterface{Name: nif.Name, Address: nif.Address})
		}
	}
	if out.NetInterfaces.IPv4 == nil {
		out.NetInterfaces.IPv4 = []DDNSNetInterface{}
	}
	if out.NetInterfaces.IPv6 == nil {
		out.NetInterfaces.IPv6 = []DDNSNetInterface{}
	}
	return out, nil
}

// Start 启动后台定时调度器。
func (m *DDNSManager) Start(ctx context.Context) {
	go func() {
		// 启动 5 秒后尝试首次执行（若已开启）
		initTimer := time.NewTimer(5 * time.Second)
		defer initTimer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-initTimer.C:
			cfg, err := m.LoadConfig(ctx)
			if err == nil && cfg.Enabled && len(cfg.Profiles) > 0 {
				m.RunOnce(ctx, false)
			}
		case <-m.wakeCh:
			cfg, err := m.LoadConfig(ctx)
			if err == nil && cfg.Enabled && len(cfg.Profiles) > 0 {
				m.RunOnce(ctx, true)
			}
		}

		for {
			interval := 300 * time.Second
			if cfg, err := m.LoadConfig(ctx); err == nil && cfg.IntervalSec >= 30 {
				interval = time.Duration(cfg.IntervalSec) * time.Second
			}
			t := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
				cfg, err := m.LoadConfig(ctx)
				if err == nil && cfg.Enabled && len(cfg.Profiles) > 0 {
					m.RunOnce(ctx, false)
				}
			case <-m.wakeCh:
				t.Stop()
				cfg, err := m.LoadConfig(ctx)
				if err == nil && cfg.Enabled && len(cfg.Profiles) > 0 {
					m.RunOnce(ctx, true)
				}
			}
		}
	}()
}

// RunOnce 立即执行一次 DDNS 检测与更新。
func (m *DDNSManager) RunOnce(ctx context.Context, force bool) []DDNSProfileStatus {
	cfg, err := m.LoadConfig(ctx)
	if err != nil {
		m.appendLog("系统", "error", "读取 DDNS 配置失败："+err.Error())
		return nil
	}

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	m.running = true
	if force {
		m.caches = map[string]*[2]ddnsutil.IpCache{}
	}
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
	}()

	results := make([]DDNSProfileStatus, 0, len(cfg.Profiles))
	for _, p := range cfg.Profiles {
		if ctx.Err() != nil {
			break
		}
		if !p.Enabled {
			continue
		}
		st := m.runProfile(p)
		results = append(results, st)
	}
	return results
}

func (m *DDNSManager) runProfile(p DDNSProfile) DDNSProfileStatus {
	now := time.Now()
	st := DDNSProfileStatus{
		ProfileID:   p.ID,
		Name:        p.Name,
		Provider:    p.Provider,
		Enabled:     p.Enabled,
		IPv4Status:  "disabled",
		IPv4Domains: p.IPv4Domains,
		IPv6Status:  "disabled",
		IPv6Domains: p.IPv6Domains,
		LastRunAt:   &now,
	}

	provider := selectDDNSProvider(p.Provider)
	if provider == nil {
		st.LastError = "不支持的 DNS 服务商：" + p.Provider
		m.appendLog(p.Name, "error", st.LastError)
		m.saveStatus(p.ID, st)
		return st
	}

	dc := &ddnsconf.DnsConfig{
		Name: p.Name,
		DNS: ddnsconf.DNS{
			Name:     p.Provider,
			ID:       p.IDKey,
			Secret:   p.Secret,
			ExtParam: p.ExtParam,
		},
		TTL: p.TTL,
	}
	dc.Ipv4.Enable = p.IPv4Enable
	dc.Ipv4.GetType = p.IPv4GetType
	dc.Ipv4.URL = p.IPv4URL
	dc.Ipv4.NetInterface = p.IPv4NetInterface
	dc.Ipv4.Cmd = p.IPv4Cmd
	dc.Ipv4.Domains = p.IPv4Domains
	dc.Ipv6.Enable = p.IPv6Enable
	dc.Ipv6.GetType = p.IPv6GetType
	dc.Ipv6.URL = p.IPv6URL
	dc.Ipv6.NetInterface = p.IPv6NetInterface
	dc.Ipv6.Ipv6Reg = p.IPv6Reg
	dc.Ipv6.Cmd = p.IPv6Cmd
	dc.Ipv6.Domains = p.IPv6Domains

	m.mu.Lock()
	cache, ok := m.caches[p.ID]
	if !ok {
		cache = &[2]ddnsutil.IpCache{{}, {}}
		m.caches[p.ID] = cache
	}
	m.mu.Unlock()

	provider.Init(dc, &cache[0], &cache[1])
	domains := provider.AddUpdateDomainRecords()

	if p.IPv4Enable {
		st.IPv4Addr = domains.Ipv4Addr
		st.IPv4Status = summarizeDomainStatus(domains.Ipv4Domains, domains.Ipv4Addr)
		m.logDomainResult(p.Name, "IPv4", domains.Ipv4Addr, domains.Ipv4Domains)
	}
	if p.IPv6Enable {
		st.IPv6Addr = domains.Ipv6Addr
		st.IPv6Status = summarizeDomainStatus(domains.Ipv6Domains, domains.Ipv6Addr)
		m.logDomainResult(p.Name, "IPv6", domains.Ipv6Addr, domains.Ipv6Domains)
	}

	m.saveStatus(p.ID, st)
	return st
}

func summarizeDomainStatus(domains []*ddnsconf.Domain, ip string) string {
	if ip == "" {
		return "failed"
	}
	hasUpdated := false
	hasFailed := false
	for _, d := range domains {
		switch d.UpdateStatus {
		case ddnsconf.UpdatedSuccess:
			hasUpdated = true
		case ddnsconf.UpdatedFailed:
			hasFailed = true
		}
	}
	if hasFailed {
		return "failed"
	}
	if hasUpdated {
		return "updated"
	}
	return "unchanged"
}

func (m *DDNSManager) logDomainResult(profile, family, ip string, domains []*ddnsconf.Domain) {
	if ip == "" {
		m.appendLog(profile, "error", fmt.Sprintf("%s 未能获取到公网地址", family))
		return
	}
	for _, d := range domains {
		switch d.UpdateStatus {
		case ddnsconf.UpdatedSuccess:
			m.appendLog(profile, "ok", fmt.Sprintf("%s 更新成功：%s → %s", family, d.String(), ip))
		case ddnsconf.UpdatedFailed:
			m.appendLog(profile, "error", fmt.Sprintf("%s 更新失败：%s（IP: %s）", family, d.String(), ip))
		default:
			m.appendLog(profile, "info", fmt.Sprintf("%s 地址未变化：%s（%s）", family, d.String(), ip))
		}
	}
}

func (m *DDNSManager) saveStatus(id string, st DDNSProfileStatus) {
	m.mu.Lock()
	m.statuses[id] = st
	m.mu.Unlock()
}

func (m *DDNSManager) appendLog(profile, level, msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := DDNSLogEntry{
		Time:    time.Now(),
		Profile: profile,
		Level:   level,
		Message: msg,
	}
	// 最新的放在最前面
	m.logs = append([]DDNSLogEntry{entry}, m.logs...)
	if len(m.logs) > 100 {
		m.logs = m.logs[:100]
	}
}

func selectDDNSProvider(name string) ddnsdns.DNS {
	switch name {
	case "alidns":
		return &ddnsdns.Alidns{}
	case "aliesa":
		return &ddnsdns.Aliesa{}
	case "tencentcloud":
		return &ddnsdns.TencentCloud{}
	case "trafficroute":
		return &ddnsdns.TrafficRoute{}
	case "dnspod":
		return &ddnsdns.Dnspod{}
	case "dnsla":
		return &ddnsdns.Dnsla{}
	case "cloudflare":
		return &ddnsdns.Cloudflare{}
	case "huaweicloud":
		return &ddnsdns.Huaweicloud{}
	case "callback":
		return &ddnsdns.Callback{}
	case "baiducloud":
		return &ddnsdns.BaiduCloud{}
	case "porkbun":
		return &ddnsdns.Porkbun{}
	case "godaddy":
		return &ddnsdns.GoDaddyDNS{}
	case "namecheap":
		return &ddnsdns.NameCheap{}
	case "namesilo":
		return &ddnsdns.NameSilo{}
	case "vercel":
		return &ddnsdns.Vercel{}
	case "dynadot":
		return &ddnsdns.Dynadot{}
	case "dynv6":
		return &ddnsdns.Dynv6{}
	case "spaceship":
		return &ddnsdns.Spaceship{}
	case "nowcn":
		return &ddnsdns.Nowcn{}
	case "eranet":
		return &ddnsdns.Eranet{}
	case "tnethk":
		return &ddnsdns.Tnethk{}
	case "gcore":
		return &ddnsdns.Gcore{}
	case "edgeone":
		return &ddnsdns.EdgeOne{}
	case "nsone":
		return &ddnsdns.NSOne{}
	case "name_com":
		return &ddnsdns.NameCom{}
	case "rainyun":
		return &ddnsdns.Rainyun{}
	case "hipmdnsmgr":
		return &ddnsdns.HiPMDnsMgr{}
	case "cloudns":
		return &ddnsdns.ClouDNS{}
	case "desec":
		return &ddnsdns.DeSEC{}
	default:
		return nil
	}
}

func maskDDNSConfig(cfg DDNSConfig) DDNSConfig {
	out := DDNSConfig{
		Enabled:     cfg.Enabled,
		IntervalSec: cfg.IntervalSec,
		Profiles:    make([]DDNSProfile, 0, len(cfg.Profiles)),
	}
	for _, p := range cfg.Profiles {
		cp := p
		cp.HasSecret = p.Secret != ""
		cp.Secret = ""
		out.Profiles = append(out.Profiles, cp)
	}
	return out
}

func cleanDomains(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == '\n' || r == '\r' || r == ',' || r == ';'
		}) {
			d := strings.TrimSpace(part)
			if d == "" || seen[d] {
				continue
			}
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

func newDDNSID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "ddns_" + hex.EncodeToString(b[:])
}

// ApplyDDNSEndpoint 将某个 DDNS 域名一键写入 WireGuard 对外访问地址。
func (s *Service) ApplyDDNSEndpoint(ctx context.Context, domain string, port int, a Actor) (string, error) {
	domain = strings.TrimSpace(domain)
	// 去除 ddns-go 的 "sub:domain.com" 冒号语法或参数 "?..."
	if idx := strings.IndexByte(domain, '?'); idx >= 0 {
		domain = domain[:idx]
	}
	domain = strings.ReplaceAll(domain, ":", ".")
	domain = strings.Trim(domain, ".")
	if domain == "" {
		return "", fmt.Errorf("域名不能为空")
	}
	ep := domain
	if port > 0 && port <= 65535 {
		ep = fmt.Sprintf("%s:%d", domain, port)
	}
	if err := s.SetSettings(ctx, map[string]string{"server_endpoint": ep}, a); err != nil {
		return "", err
	}
	return ep, nil
}
