package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"wghub/internal/model"
	"wghub/internal/wgkey"
)

const (
	BridgeInviteKind    = "wghub-bridge"
	BridgeInviteVersion = 1
	BridgeDefaultMTU    = 1380
	BridgeKeepalive     = 25
	BridgeSpokeRemark   = "桥接节点"
)

// BridgeHubCreateInput 创建云端桥接中心的输入参数。
type BridgeHubCreateInput struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	ListenPort int    `json:"listen_port"`
	MTU        int    `json:"mtu"`
	AllowLAN   bool   `json:"allow_lan"`
}

// BridgeSpokeInput 向桥接中心添加接入节点的输入参数。
type BridgeSpokeInput struct {
	Name       string   `json:"name"`
	LANSubnets []string `json:"lan_subnets"`
	Remark     string   `json:"remark"`
}

// BridgeHubView 桥接中心详情视图。
type BridgeHubView struct {
	Interface      model.Interface   `json:"interface"`
	TunnelSubnet   string            `json:"tunnel_subnet"`
	PublicEndpoint string            `json:"public_endpoint"`
	Spokes         []BridgeSpokeView `json:"spokes"`
}

// BridgeSpokeView 桥接中心下的单个接入节点视图。
type BridgeSpokeView struct {
	PeerID         int64    `json:"peer_id"`
	Name           string   `json:"name"`
	TunnelIP       string   `json:"tunnel_ip"`
	LANSubnets     []string `json:"lan_subnets"`
	PeerSubnets    []string `json:"peer_subnets"`
	Enabled        bool     `json:"enabled"`
	Online         bool     `json:"online"`
	Remark         string   `json:"remark"`
	HasManagedKeys bool     `json:"has_managed_keys"`
}

// BridgeInvite 桥接节点接入邀请文件（JSON）。
type BridgeInvite struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	Hub     struct {
		Name          string `json:"name"`
		PublicKey     string `json:"public_key"`
		Endpoint      string `json:"endpoint"`
		TunnelSubnet  string `json:"tunnel_subnet"`
		TunnelAddress string `json:"tunnel_address"`
		SyncURL       string `json:"sync_url,omitempty"`
	} `json:"hub"`
	Spoke struct {
		Name             string   `json:"name"`
		PrivateKey       string   `json:"private_key"`
		PresharedKey     string   `json:"preshared_key"`
		TunnelAddress    string   `json:"tunnel_address"`
		OwnLANSubnets    []string `json:"own_lan_subnets"`
		RemoteLANSubnets []string `json:"remote_lan_subnets"`
		MTU              int      `json:"mtu"`
	} `json:"spoke"`
}

// BridgeSpokeCreated 添加桥接节点或重新导出邀请的返回结果。
type BridgeSpokeCreated struct {
	HubID      int64        `json:"hub_id"`
	HubName    string       `json:"hub_name"`
	PeerID     int64        `json:"peer_id"`
	SpokeName  string       `json:"spoke_name"`
	TunnelIP   string       `json:"tunnel_ip"`
	Invite     BridgeInvite `json:"invite"`
	InviteJSON string       `json:"invite_json"`
	PeerConf   string       `json:"peer_conf"`
	Warnings   []string     `json:"warnings"`
}

// BridgeImportInput 纯内网节点导入桥接邀请的输入。
type BridgeImportInput struct {
	InviteJSON    string `json:"invite_json"`
	InterfaceName string `json:"interface_name"`
	ListenPort    int    `json:"listen_port"`
	AllowLAN      *bool  `json:"allow_lan"`
}

// BridgeImported 导入或同步桥接邀请的结果。
type BridgeImported struct {
	Updated       bool     `json:"updated"`
	InterfaceID   int64    `json:"interface_id"`
	InterfaceName string   `json:"interface_name"`
	PeerID        int64    `json:"peer_id"`
	HubEndpoint   string   `json:"hub_endpoint"`
	TunnelAddress string   `json:"tunnel_address"`
	AllowedIPs    []string `json:"allowed_ips"`
	Warnings      []string `json:"warnings"`
}

// ListBridgeHubs 返回本机所有桥接中心（EnableRelay=true）及其下属节点。
func (s *Service) ListBridgeHubs(ctx context.Context) ([]BridgeHubView, error) {
	ifaces, err := s.ListInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]BridgeHubView, 0)
	for _, it := range ifaces {
		if !it.EnableRelay {
			continue
		}
		peers, err := s.Store.ListPeers(ctx, it.ID)
		if err != nil {
			continue
		}
		s.Cache.EnrichPeers(peers)
		tunnelSubnet := ""
		if len(it.Addresses) > 0 {
			tunnelSubnet = subnetOf(it.Addresses[0])
		}
		ep, _ := s.serverEndpoint(ctx, &it)
		spokes := make([]BridgeSpokeView, 0, len(peers))
		for _, p := range peers {
			tIP, lans := splitTunnelAndLAN(p.AllowedIPs, tunnelSubnet)
			spokes = append(spokes, BridgeSpokeView{
				PeerID:         p.ID,
				Name:           p.Name,
				TunnelIP:       tIP,
				LANSubnets:     lans,
				PeerSubnets:    p.ClientAllowedIPs,
				Enabled:        p.Enabled,
				Online:         p.Online,
				Remark:         p.Remark,
				HasManagedKeys: wgkey.Validate(p.ClientPrivateKey),
			})
		}
		out = append(out, BridgeHubView{
			Interface:      it,
			TunnelSubnet:   tunnelSubnet,
			PublicEndpoint: ep,
			Spokes:         spokes,
		})
	}
	return out, nil
}

// CreateBridgeHub 在当前公网机器/云服务器上创建一个云端桥接中心接口。
func (s *Service) CreateBridgeHub(ctx context.Context, in BridgeHubCreateInput, a Actor) (*BridgeHubView, error) {
	mtu := in.MTU
	if mtu <= 0 {
		mtu = BridgeDefaultMTU
	}
	enabled, autostart, isolate, relay := true, true, false, true
	allowLAN := in.AllowLAN
	addrs := []string{}
	if strings.TrimSpace(in.Address) != "" {
		addrs = []string{strings.TrimSpace(in.Address)}
	}
	it, err := s.CreateInterface(ctx, CreateInterfaceInput{
		Name:         strings.TrimSpace(in.Name),
		Addresses:    addrs,
		ListenPort:   in.ListenPort,
		MTU:          mtu,
		DNSMode:      model.DNSModeOff,
		RouteTable:   model.RouteTableClient,
		Enabled:      &enabled,
		Autostart:    &autostart,
		AllowLAN:     &allowLAN,
		IsolatePeers: &isolate,
		EnableRelay:  &relay,
	}, a)
	if err != nil {
		return nil, err
	}
	tunnelSubnet := ""
	if len(it.Addresses) > 0 {
		tunnelSubnet = subnetOf(it.Addresses[0])
	}
	ep, _ := s.serverEndpoint(ctx, it)
	return &BridgeHubView{
		Interface:      *it,
		TunnelSubnet:   tunnelSubnet,
		PublicEndpoint: ep,
		Spokes:         []BridgeSpokeView{},
	}, nil
}

// AddBridgeSpoke 向指定的桥接中心添加一个接入节点，并同步所有同桥节点的互通路由范围。
func (s *Service) AddBridgeSpoke(ctx context.Context, hubID int64, in BridgeSpokeInput, a Actor) (*BridgeSpokeCreated, error) {
	it, err := s.Store.GetInterface(ctx, hubID)
	if err != nil {
		return nil, fmt.Errorf("桥接中心不存在：%w", err)
	}
	if !it.EnableRelay {
		return nil, fmt.Errorf("连接「%s」未开启桥接中继模式", it.Name)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("请填写接入节点名称（如：家里内网、公司办公网、手机）")
	}
	lans, err := normalizeSubnets(in.LANSubnets, false)
	if err != nil {
		return nil, fmt.Errorf("节点内网网段：%w", err)
	}
	existingPeers, err := s.Store.ListPeers(ctx, it.ID)
	if err != nil {
		return nil, err
	}
	tunnelIP := nextFreeIP(it, existingPeers)
	if _, _, perr := net.ParseCIDR(tunnelIP); perr != nil {
		return nil, fmt.Errorf("分配隧道地址失败：%w", perr)
	}

	allowed := append([]string{tunnelIP}, lans...)
	remark := strings.TrimSpace(in.Remark)
	if remark == "" {
		remark = BridgeSpokeRemark
	} else if !strings.HasPrefix(remark, BridgeSpokeRemark) {
		remark = BridgeSpokeRemark + " · " + remark
	}
	tunnelSubnet := ""
	if len(it.Addresses) > 0 {
		tunnelSubnet = subnetOf(it.Addresses[0])
	}
	clientAllowed := []string{}
	if tunnelSubnet != "" {
		clientAllowed = append(clientAllowed, tunnelSubnet)
	}
	enabled := true
	p, err := s.CreatePeer(ctx, PeerInput{
		InterfaceID:      it.ID,
		Name:             name,
		AllowedIPs:       allowed,
		RouteMode:        model.RouteModeCustom,
		ClientAllowedIPs: clientAllowed,
		Keepalive:        BridgeKeepalive,
		GenerateKeys:     true,
		Enabled:          &enabled,
		Remark:           remark,
	}, a)
	if err != nil {
		return nil, err
	}

	// 同步该桥接中心下所有节点的 ClientAllowedIPs，确保每个节点都能访问隧道网段 + 其他所有节点的内网网段
	if err := s.syncBridgeSpokeRoutes(ctx, it); err != nil {
		s.Log.Warn("同步桥接节点路由范围失败", "hub", it.Name, "err", err)
	}

	return s.GetBridgeSpokeInvite(ctx, p.ID, a)
}

// GetBridgeSpokeInvite 导出（或重现）某个桥接节点的最新接入邀请与标准 wg-quick 配置。
func (s *Service) GetBridgeSpokeInvite(ctx context.Context, peerID int64, a Actor) (*BridgeSpokeCreated, error) {
	p, err := s.Store.GetPeer(ctx, peerID)
	if err != nil {
		return nil, fmt.Errorf("节点不存在：%w", err)
	}
	it, err := s.Store.GetInterface(ctx, p.InterfaceID)
	if err != nil {
		return nil, err
	}
	if !it.EnableRelay {
		return nil, fmt.Errorf("所属连接「%s」不是桥接中心", it.Name)
	}
	if !wgkey.Validate(p.ClientPrivateKey) {
		return nil, fmt.Errorf("该节点未托管私钥，无法生成接入邀请")
	}

	// 每次导出前确保所有同桥节点的互通网段都是最新的
	_ = s.syncBridgeSpokeRoutes(ctx, it)
	p, _ = s.Store.GetPeer(ctx, peerID)

	tunnelSubnet := ""
	tunnelAddr := ""
	if len(it.Addresses) > 0 {
		tunnelAddr = it.Addresses[0]
		tunnelSubnet = subnetOf(tunnelAddr)
	}
	hubPub, err := wgkey.PublicKey(it.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("推导桥接中心公钥失败：%w", err)
	}
	ep, epWarn := s.serverEndpoint(ctx, it)

	spokeIP, ownLANs := splitTunnelAndLAN(p.AllowedIPs, tunnelSubnet)
	maskBits := "24"
	if _, ipNet, err := net.ParseCIDR(tunnelSubnet); err == nil {
		ones, _ := ipNet.Mask.Size()
		maskBits = fmt.Sprintf("%d", ones)
	}
	spokeTunnelCIDR := hostIP(spokeIP) + "/" + maskBits

	remoteLANs := []string{}
	for _, cidr := range p.ClientAllowedIPs {
		if cidr != tunnelSubnet && cidr != spokeIP {
			remoteLANs = append(remoteLANs, cidr)
		}
	}

	inv := BridgeInvite{
		Kind:    BridgeInviteKind,
		Version: BridgeInviteVersion,
	}
	inv.Hub.Name = it.Name
	inv.Hub.PublicKey = hubPub
	inv.Hub.Endpoint = ep
	inv.Hub.TunnelSubnet = tunnelSubnet
	inv.Hub.TunnelAddress = tunnelAddr
	if gw := hostIP(tunnelAddr); gw != "" {
		port := s.WebPort
		if port <= 0 {
			port = 9090
		}
		inv.Hub.SyncURL = fmt.Sprintf("http://%s:%d", gw, port)
	}
	inv.Spoke.Name = p.Name
	inv.Spoke.PrivateKey = p.ClientPrivateKey
	inv.Spoke.PresharedKey = p.PresharedKey
	inv.Spoke.TunnelAddress = spokeTunnelCIDR
	inv.Spoke.OwnLANSubnets = ownLANs
	inv.Spoke.RemoteLANSubnets = remoteLANs
	inv.Spoke.MTU = it.MTU

	raw, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		return nil, err
	}

	out := &BridgeSpokeCreated{
		HubID:      it.ID,
		HubName:    it.Name,
		PeerID:     p.ID,
		SpokeName:  p.Name,
		TunnelIP:   hostIP(spokeIP),
		Invite:     inv,
		InviteJSON: string(raw),
	}
	if res, err := s.PeerConfig(ctx, p.ID); err == nil {
		out.PeerConf = res.Conf
		if res.Warning != "" {
			out.Warnings = appendWarning(out.Warnings, res.Warning)
		}
	}
	if epWarn != "" {
		out.Warnings = appendWarning(out.Warnings, epWarn)
	}
	if ep == "" {
		out.Warnings = append(out.Warnings, "当前桥接中心尚未设置「对外访问地址」（公网 IP 或 DDNS 域名），请先到「系统设置 → 接入设置」或「DDNS」页面配置后再导出邀请")
	}
	out.Warnings = append(out.Warnings, "邀请文件包含节点私钥与预共享密钥，请通过安全方式传给接入节点")
	if len(remoteLANs) == 0 {
		out.Warnings = append(out.Warnings, "当前桥接中心下尚无其他节点暴露内网网段；后续新增其他内网节点后，重新导出并导入即可自动同步路由")
	}
	return out, nil
}

// ImportBridgeInvite 在纯内网节点上导入云端桥接邀请（如已接入同一桥接中心则原地同步最新路由）。
func (s *Service) ImportBridgeInvite(ctx context.Context, in BridgeImportInput, a Actor) (*BridgeImported, error) {
	var inv BridgeInvite
	if err := json.Unmarshal([]byte(strings.TrimSpace(in.InviteJSON)), &inv); err != nil {
		return nil, fmt.Errorf("邀请文件不是合法的 JSON：%w", err)
	}
	if inv.Kind != BridgeInviteKind {
		return nil, fmt.Errorf("这不是云端桥接邀请文件（期望 kind=%s）", BridgeInviteKind)
	}
	if !wgkey.Validate(inv.Hub.PublicKey) || !wgkey.Validate(inv.Spoke.PrivateKey) {
		return nil, fmt.Errorf("邀请文件中的密钥格式无效")
	}
	if strings.TrimSpace(inv.Hub.Endpoint) == "" {
		return nil, fmt.Errorf("邀请文件缺少桥接中心的公网地址（endpoint），请先在云端桥接中心设置对外访问地址后重新导出")
	}

	allowed := []string{}
	seen := map[string]bool{}
	addCIDR := func(c string) {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			return
		}
		seen[c] = true
		allowed = append(allowed, c)
	}
	// 放行整个桥接隧道网段（如 10.235.0.0/24），确保后续新加入的手机/电脑客户端无需重新导入也能直接互通
	if strings.TrimSpace(inv.Hub.TunnelSubnet) != "" {
		addCIDR(inv.Hub.TunnelSubnet)
	} else {
		addCIDR(hostIP(inv.Hub.TunnelAddress) + "/32")
	}
	for _, sub := range inv.Spoke.RemoteLANSubnets {
		addCIDR(sub)
	}
	host, port := splitHostPort(inv.Hub.Endpoint)

	// 检查本机是否已经连过这个 Hub（同公钥）—— 若已存在则原地同步 AllowedIPs 与 Endpoint
	ifaces, err := s.Store.ListInterfaces(ctx)
	if err == nil {
		for _, it := range ifaces {
			peers, perr := s.Store.ListPeers(ctx, it.ID)
			if perr != nil {
				continue
			}
			for _, p := range peers {
				if p.PublicKey == inv.Hub.PublicKey {
					p.AllowedIPs = allowed
					p.EndpointHost = host
					p.EndpointPort = port
					if p.Keepalive <= 0 {
						p.Keepalive = BridgeKeepalive
					}
					if err := s.Store.UpdatePeer(ctx, &p); err != nil {
						return nil, err
					}
					if strings.TrimSpace(inv.Hub.SyncURL) != "" {
						_ = s.Store.SetSetting(ctx, bridgeSyncURLKey(p.ID), strings.TrimSpace(inv.Hub.SyncURL))
					}
					if s.Core != nil {
						_, _ = s.Core.Reconcile(ctx)
					}
					s.audit(ctx, a, "bridge.sync", "peer", fmt.Sprintf("%d", p.ID), p.Name, "", "ok", "已同步云端桥接路由")
					return &BridgeImported{
						Updated:       true,
						InterfaceID:   it.ID,
						InterfaceName: it.Name,
						PeerID:        p.ID,
						HubEndpoint:   inv.Hub.Endpoint,
						TunnelAddress: inv.Spoke.TunnelAddress,
						AllowedIPs:    allowed,
					}, nil
				}
			}
		}
	}

	// 首次接入：新建客户端接口（RouteTable=client, AllowLAN=true，自动开启 NAT 使本机内网主机无需额外配置静态路由）
	mtu := inv.Spoke.MTU
	if mtu <= 0 {
		mtu = BridgeDefaultMTU
	}
	enabled, autostart := true, true
	allowLAN := true
	if in.AllowLAN != nil {
		allowLAN = *in.AllowLAN
	}
	it, err := s.CreateInterface(ctx, CreateInterfaceInput{
		Name:       strings.TrimSpace(in.InterfaceName),
		PrivateKey: inv.Spoke.PrivateKey,
		Addresses:  []string{inv.Spoke.TunnelAddress},
		ListenPort: in.ListenPort,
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

	hubName := strings.TrimSpace(inv.Hub.Name)
	if hubName == "" {
		hubName = "云端桥接中心"
	} else {
		hubName = "云端桥接 · " + hubName
	}
	p, err := s.CreatePeer(ctx, PeerInput{
		InterfaceID:      it.ID,
		Name:             hubName,
		PublicKey:        inv.Hub.PublicKey,
		PresharedKey:     inv.Spoke.PresharedKey,
		AllowedIPs:       allowed,
		RouteMode:        model.RouteModeCustom,
		ClientAllowedIPs: allowed,
		EndpointHost:     host,
		EndpointPort:     port,
		Keepalive:        BridgeKeepalive,
		Enabled:          &enabled,
		Remark:           BridgeSpokeRemark + "（上联云桥）",
	}, a)
	if err != nil {
		_ = s.DeleteInterface(ctx, it.ID, a)
		return nil, err
	}
	if strings.TrimSpace(inv.Hub.SyncURL) != "" {
		_ = s.Store.SetSetting(ctx, bridgeSyncURLKey(p.ID), strings.TrimSpace(inv.Hub.SyncURL))
	}

	return &BridgeImported{
		Updated:       false,
		InterfaceID:   it.ID,
		InterfaceName: it.Name,
		PeerID:        p.ID,
		HubEndpoint:   inv.Hub.Endpoint,
		TunnelAddress: inv.Spoke.TunnelAddress,
		AllowedIPs:    allowed,
	}, nil
}

// syncBridgeSpokeRoutes 汇总同一桥接中心下所有节点的内网网段，更新每个节点的 ClientAllowedIPs。
func (s *Service) syncBridgeSpokeRoutes(ctx context.Context, hub *model.Interface) error {
	peers, err := s.Store.ListPeers(ctx, hub.ID)
	if err != nil {
		return err
	}
	tunnelSubnet := ""
	if len(hub.Addresses) > 0 {
		tunnelSubnet = subnetOf(hub.Addresses[0])
	}
	peerLANs := make(map[int64][]string, len(peers))
	peerTunnelIPs := make(map[int64]string, len(peers))
	for _, p := range peers {
		tIP, lans := splitTunnelAndLAN(p.AllowedIPs, tunnelSubnet)
		peerTunnelIPs[p.ID] = tIP
		peerLANs[p.ID] = lans
	}
	hubHost := ""
	if len(hub.Addresses) > 0 {
		if h := hostIP(hub.Addresses[0]); h != "" {
			hubHost = h + "/32"
		}
	}
	for _, p := range peers {
		routes := []string{}
		seen := map[string]bool{}
		add := func(c string) {
			if c != "" && !seen[c] {
				seen[c] = true
				routes = append(routes, c)
			}
		}
		if tunnelSubnet != "" {
			add(tunnelSubnet)
		} else {
			add(hubHost)
		}
		for _, other := range peers {
			if other.ID == p.ID {
				continue
			}
			if tunnelSubnet == "" {
				add(peerTunnelIPs[other.ID])
			}
			for _, lan := range peerLANs[other.ID] {
				add(lan)
			}
		}
		p.RouteMode = model.RouteModeCustom
		p.ClientAllowedIPs = routes
		if err := s.Store.UpdatePeer(ctx, &p); err != nil {
			return err
		}
	}
	return nil
}

func splitTunnelAndLAN(allowed []string, tunnelSubnet string) (string, []string) {
	_, tNet, _ := net.ParseCIDR(tunnelSubnet)
	tunnelIP := ""
	lans := []string{}
	for _, cidr := range allowed {
		ip, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err != nil {
			continue
		}
		ones, bits := ipNet.Mask.Size()
		if tunnelIP == "" && ones == bits && tNet != nil && tNet.Contains(ip) {
			tunnelIP = cidr
			continue
		}
		lans = append(lans, cidr)
	}
	return tunnelIP, lans
}
