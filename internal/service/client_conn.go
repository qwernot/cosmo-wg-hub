package service

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"wghub/internal/model"
	"wghub/internal/wgconf"
	"wghub/internal/wgkey"
)

const ClientPeerRemark = "客户端连接"

// ClientConnView 面向「客户端连接」页面的扁平视图（一条连接 + 它所连的远端服务端）。
type ClientConnView struct {
	InterfaceID     int64      `json:"interface_id"`
	InterfaceName   string     `json:"interface_name"`
	PeerID          int64      `json:"peer_id"`
	Name            string     `json:"name"`
	LocalAddresses  []string   `json:"local_addresses"`
	MTU             int        `json:"mtu"`
	Enabled         bool       `json:"enabled"`
	Up              bool       `json:"up"`
	AllowLAN        bool       `json:"allow_lan"`
	ServerPublicKey string     `json:"server_public_key"`
	Endpoint        string     `json:"endpoint"`
	AllowedIPs      []string   `json:"allowed_ips"`
	Keepalive       int        `json:"persistent_keepalive"`
	Online          bool       `json:"online"`
	LastHandshake   *time.Time `json:"last_handshake,omitempty"`
	RxBytes         int64      `json:"rx_bytes"`
	TxBytes         int64      `json:"tx_bytes"`
	RxRate          float64    `json:"rx_rate"`
	TxRate          float64    `json:"tx_rate"`
}

// ClientImportInput 粘贴标准 WireGuard .conf 创建客户端连接的输入。
type ClientImportInput struct {
	Name          string `json:"name"`
	InterfaceName string `json:"interface_name"`
	ConfText      string `json:"conf_text"`
	AllowLAN      *bool  `json:"allow_lan"`
}

// ClientManualInput 手动表单创建或编辑客户端连接的输入。
type ClientManualInput struct {
	Name            string   `json:"name"`
	InterfaceName   string   `json:"interface_name"`
	PrivateKey      string   `json:"private_key"`
	LocalAddresses  []string `json:"local_addresses"`
	MTU             int      `json:"mtu"`
	ServerPublicKey string   `json:"server_public_key"`
	PresharedKey    string   `json:"preshared_key"`
	Endpoint        string   `json:"endpoint"`
	AllowedIPs      []string `json:"allowed_ips"`
	Keepalive       int      `json:"persistent_keepalive"`
	AllowLAN        *bool    `json:"allow_lan"`
}

// IsClientInterface 判断一条接口是否为「客户端连接」（用于主动连别人，区别于服务端连接与云桥中心）。
func IsClientInterface(it *model.Interface, peers []model.Peer) bool {
	if it == nil || it.EnableRelay {
		return false
	}
	if len(peers) != 1 {
		return false
	}
	p := peers[0]
	if strings.HasPrefix(p.Remark, ClientPeerRemark) || strings.HasPrefix(p.Remark, BridgeSpokeRemark) {
		return true
	}
	return it.RouteTable == model.RouteTableClient && strings.TrimSpace(p.EndpointHost) != ""
}

// ListClientConns 返回本机全部「客户端连接」及其实时握手与流量状态。
func (s *Service) ListClientConns(ctx context.Context) ([]ClientConnView, error) {
	ifaces, err := s.ListInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ClientConnView, 0)
	for i := range ifaces {
		it := ifaces[i]
		peers, err := s.ListPeers(ctx, it.ID)
		if err != nil || !IsClientInterface(&it, peers) {
			continue
		}
		p := peers[0]
		ep := formatEndpoint(p.EndpointHost, p.EndpointPort)
		var lh *time.Time
		if !p.LastHandshake.IsZero() {
			t := p.LastHandshake
			lh = &t
		}
		out = append(out, ClientConnView{
			InterfaceID:     it.ID,
			InterfaceName:   it.Name,
			PeerID:          p.ID,
			Name:            p.Name,
			LocalAddresses:  it.Addresses,
			MTU:             it.MTU,
			Enabled:         it.Enabled,
			Up:              it.Up,
			AllowLAN:        it.AllowLAN,
			ServerPublicKey: p.PublicKey,
			Endpoint:        ep,
			AllowedIPs:      p.AllowedIPs,
			Keepalive:       p.Keepalive,
			Online:          p.Online,
			LastHandshake:   lh,
			RxBytes:         p.RxBytes,
			TxBytes:         p.TxBytes,
			RxRate:          p.RxRate,
			TxRate:          p.TxRate,
		})
	}
	return out, nil
}

// ImportClientConf 解析标准 WireGuard 客户端 .conf 并一键建立客户端连接。
func (s *Service) ImportClientConf(ctx context.Context, in ClientImportInput, a Actor) (*ClientConnView, error) {
	parsed, err := wgconf.Parse(in.ConfText)
	if err != nil {
		return nil, fmt.Errorf("配置解析失败：%w", err)
	}
	if len(parsed.Peers) == 0 {
		return nil, fmt.Errorf("配置中缺少 [Peer] 对端服务端段落")
	}
	peerSec := parsed.Peers[0]
	allowLAN := true
	if in.AllowLAN != nil {
		allowLAN = *in.AllowLAN
	}
	ep := strings.TrimSpace(peerSec.Endpoint)
	host, _ := splitHostPort(ep)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		if host != "" {
			name = host
		} else {
			name = "外部服务端"
		}
	}
	addrs := widenHostAddresses(parsed.Interface.Addresses, peerSec.AllowedIPs)
	return s.CreateClientManual(ctx, ClientManualInput{
		Name:            name,
		InterfaceName:   strings.TrimSpace(in.InterfaceName),
		PrivateKey:      parsed.Interface.PrivateKey,
		LocalAddresses:  addrs,
		MTU:             parsed.Interface.MTU,
		ServerPublicKey: peerSec.PublicKey,
		PresharedKey:    peerSec.PresharedKey,
		Endpoint:        ep,
		AllowedIPs:      peerSec.AllowedIPs,
		Keepalive:       peerSec.Keepalive,
		AllowLAN:        &allowLAN,
	}, a)
}

// CreateClientManual 通过结构化参数创建一条「客户端连接」。
func (s *Service) CreateClientManual(ctx context.Context, in ClientManualInput, a Actor) (*ClientConnView, error) {
	if !wgkey.Validate(in.ServerPublicKey) {
		return nil, fmt.Errorf("对端服务端公钥（PublicKey）格式无效")
	}
	if strings.TrimSpace(in.Endpoint) == "" {
		return nil, fmt.Errorf("请填写对端服务端地址（Endpoint，如 host:51820）")
	}
	host, port := splitHostPort(in.Endpoint)
	if host == "" || port <= 0 {
		return nil, fmt.Errorf("对端服务端地址格式不正确，应为 host:port（IPv6 为 [addr]:port）")
	}
	allowed, err := normalizeSubnets(in.AllowedIPs, true)
	if err != nil {
		return nil, fmt.Errorf("允许访问的远端网段（AllowedIPs）：%w", err)
	}
	mtu := in.MTU
	if mtu <= 0 {
		mtu = 1380
	}
	keepalive := in.Keepalive
	if keepalive <= 0 {
		keepalive = 25
	}
	enabled, autostart := true, true
	allowLAN := true
	if in.AllowLAN != nil {
		allowLAN = *in.AllowLAN
	}

	it, err := s.CreateInterface(ctx, CreateInterfaceInput{
		Name:       strings.TrimSpace(in.InterfaceName),
		PrivateKey: strings.TrimSpace(in.PrivateKey),
		Addresses:  widenHostAddresses(in.LocalAddresses, allowed),
		MTU:        mtu,
		DNSMode:    model.DNSModeOff,
		RouteTable: model.RouteTableClient,
		Enabled:    &enabled,
		Autostart:  &autostart,
		AllowLAN:   &allowLAN,
	}, a)
	if err != nil {
		return nil, err
	}

	peerName := strings.TrimSpace(in.Name)
	if peerName == "" {
		peerName = host
	}
	p := &model.Peer{
		InterfaceID:      it.ID,
		Name:             peerName,
		PublicKey:        strings.TrimSpace(in.ServerPublicKey),
		PresharedKey:     strings.TrimSpace(in.PresharedKey),
		AllowedIPs:       allowed,
		RouteMode:        model.RouteModeCustom,
		ClientAllowedIPs: allowed,
		LANPolicy:        model.LANPolicyInherit,
		EndpointHost:     host,
		EndpointPort:     port,
		Keepalive:        keepalive,
		Enabled:          true,
		Remark:           ClientPeerRemark,
	}
	if err := s.Store.CreatePeer(ctx, p); err != nil {
		_ = s.DeleteInterface(ctx, it.ID, a)
		return nil, err
	}
	if s.Core != nil {
		_, _ = s.Core.Reconcile(ctx)
	}
	s.audit(ctx, a, "client.create", "interface", fmt.Sprintf("%d", it.ID), it.Name, "", "ok", "目标："+in.Endpoint)
	return &ClientConnView{
		InterfaceID:     it.ID,
		InterfaceName:   it.Name,
		PeerID:          p.ID,
		Name:            p.Name,
		LocalAddresses:  it.Addresses,
		MTU:             it.MTU,
		Enabled:         it.Enabled,
		AllowLAN:        it.AllowLAN,
		ServerPublicKey: p.PublicKey,
		Endpoint:        formatEndpoint(p.EndpointHost, p.EndpointPort),
		AllowedIPs:      p.AllowedIPs,
		Keepalive:       p.Keepalive,
	}, nil
}

// UpdateClientConn 更新已有客户端连接的对端地址、远端网段、保活间隔等。
func (s *Service) UpdateClientConn(ctx context.Context, ifaceID int64, in ClientManualInput, a Actor) (*ClientConnView, error) {
	it, err := s.Store.GetInterface(ctx, ifaceID)
	if err != nil {
		return nil, err
	}
	peers, err := s.Store.ListPeers(ctx, ifaceID)
	if err != nil || len(peers) == 0 {
		return nil, fmt.Errorf("未找到该客户端连接的对端配置")
	}
	p := peers[0]
	if newName := strings.TrimSpace(in.InterfaceName); newName != "" && newName != it.Name {
		if !ifaceNameRe.MatchString(newName) {
			return nil, fmt.Errorf("网卡名称仅支持小写字母开头、2-15 位字母/数字/下划线/短横线（如 ros、wg-home）")
		}
		if existing, gerr := s.Store.GetInterfaceByName(ctx, newName); gerr == nil && existing != nil && existing.ID != it.ID {
			return nil, fmt.Errorf("网卡名称「%s」已被其他连接占用", newName)
		}
		it.Name = newName
	}
	if strings.TrimSpace(in.PrivateKey) != "" {
		if !wgkey.Validate(in.PrivateKey) {
			return nil, fmt.Errorf("本机私钥格式无效")
		}
		it.PrivateKey = strings.TrimSpace(in.PrivateKey)
	}
	if len(in.LocalAddresses) > 0 {
		it.Addresses = widenHostAddresses(in.LocalAddresses, in.AllowedIPs)
	}
	if in.MTU > 0 {
		it.MTU = in.MTU
	}
	if in.AllowLAN != nil {
		it.AllowLAN = *in.AllowLAN
	}
	it.RouteTable = model.RouteTableClient
	if err := s.Store.UpdateInterface(ctx, it); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) != "" {
		p.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.ServerPublicKey) != "" {
		if !wgkey.Validate(in.ServerPublicKey) {
			return nil, fmt.Errorf("对端服务端公钥格式无效")
		}
		p.PublicKey = strings.TrimSpace(in.ServerPublicKey)
	}
	if strings.TrimSpace(in.PresharedKey) != "" {
		if !wgkey.Validate(in.PresharedKey) {
			return nil, fmt.Errorf("预共享密钥格式无效")
		}
		p.PresharedKey = strings.TrimSpace(in.PresharedKey)
	}
	if strings.TrimSpace(in.Endpoint) != "" {
		host, port := splitHostPort(in.Endpoint)
		if host == "" || port <= 0 {
			return nil, fmt.Errorf("对端地址格式无效，应为 host:port")
		}
		p.EndpointHost = host
		p.EndpointPort = port
	}
	if len(in.AllowedIPs) > 0 {
		allowed, err := normalizeSubnets(in.AllowedIPs, true)
		if err != nil {
			return nil, fmt.Errorf("远端网段：%w", err)
		}
		p.AllowedIPs = allowed
		p.ClientAllowedIPs = allowed
	}
	if in.Keepalive > 0 {
		p.Keepalive = in.Keepalive
	}
	if err := s.Store.UpdatePeer(ctx, &p); err != nil {
		return nil, err
	}
	if s.Core != nil {
		_, _ = s.Core.Reconcile(ctx)
	}
	s.audit(ctx, a, "client.update", "interface", fmt.Sprintf("%d", it.ID), it.Name, "", "ok", "目标："+formatEndpoint(p.EndpointHost, p.EndpointPort))
	return &ClientConnView{
		InterfaceID:     it.ID,
		InterfaceName:   it.Name,
		PeerID:          p.ID,
		Name:            p.Name,
		LocalAddresses:  it.Addresses,
		MTU:             it.MTU,
		Enabled:         it.Enabled,
		AllowLAN:        it.AllowLAN,
		ServerPublicKey: p.PublicKey,
		Endpoint:        formatEndpoint(p.EndpointHost, p.EndpointPort),
		AllowedIPs:      p.AllowedIPs,
		Keepalive:       p.Keepalive,
	}, nil
}

// widenHostAddresses 若客户端配置的本机地址是 /32（如 RouterOS 常见的 10.77.69.2/32），
// 且 AllowedIPs 里明确包含它所在的网段（如 10.77.69.0/24），自动放宽掩码为 /24 以便直达同网段网关。
func widenHostAddresses(addrs, allowed []string) []string {
	out := make([]string, 0, len(addrs))
	for _, raw := range addrs {
		raw = strings.TrimSpace(raw)
		ip, ipNet, err := net.ParseCIDR(raw)
		if err != nil {
			if raw != "" {
				out = append(out, raw)
			}
			continue
		}
		ones, bits := ipNet.Mask.Size()
		if ones == bits && ip.To4() != nil {
			for _, a := range allowed {
				if _, aNet, aerr := net.ParseCIDR(strings.TrimSpace(a)); aerr == nil {
					aOnes, aBits := aNet.Mask.Size()
					if aBits == bits && aOnes < bits && aOnes >= 8 && aNet.Contains(ip) {
						raw = fmt.Sprintf("%s/%d", ip.String(), aOnes)
						break
					}
				}
			}
		}
		out = append(out, raw)
	}
	return out
}

func formatEndpoint(host string, port int) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if port <= 0 {
		return host
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}
