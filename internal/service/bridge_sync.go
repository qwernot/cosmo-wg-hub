package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"wghub/internal/model"
	"wghub/internal/wgkey"
)

const (
	bridgeSyncInterval = 30 * time.Second
	bridgeSyncTimeout  = 3 * time.Second
)

func bridgeSyncURLKey(peerID int64) string {
	return fmt.Sprintf("bridge_sync_url_%d", peerID)
}

func bridgeSyncSig(hubPub, spokePub, psk string) string {
	key := psk
	if key == "" {
		key = hubPub
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(hubPub))
	mac.Write([]byte(":"))
	mac.Write([]byte(spokePub))
	return hex.EncodeToString(mac.Sum(nil))
}

// BridgeRoutesForSpoke 供云端桥接中心响应接入节点的自动路由拉取请求。
// 使用节点与中心共享的 PresharedKey 做 HMAC 验签，纯内存计算最新路由，零数据库写入。
func (s *Service) BridgeRoutesForSpoke(ctx context.Context, spokePub, sig string) ([]string, error) {
	spokePub = strings.TrimSpace(spokePub)
	sig = strings.TrimSpace(sig)
	if !wgkey.Validate(spokePub) || sig == "" {
		return nil, fmt.Errorf("参数无效")
	}
	ifaces, err := s.Store.ListInterfaces(ctx)
	if err != nil {
		return nil, err
	}
	for _, it := range ifaces {
		if !it.EnableRelay || !it.Enabled {
			continue
		}
		hubPub, err := wgkey.PublicKey(it.PrivateKey)
		if err != nil {
			continue
		}
		peers, err := s.Store.ListPeers(ctx, it.ID)
		if err != nil {
			continue
		}
		var target *model.Peer
		for i := range peers {
			if peers[i].PublicKey == spokePub && peers[i].Enabled {
				target = &peers[i]
				break
			}
		}
		if target == nil {
			continue
		}
		expected := bridgeSyncSig(hubPub, spokePub, target.PresharedKey)
		if !hmac.Equal([]byte(expected), []byte(sig)) {
			return nil, fmt.Errorf("签名校验失败")
		}
		return computeBridgeSpokeRoutes(&it, peers, target.ID), nil
	}
	return nil, fmt.Errorf("未找到匹配的桥接节点")
}

// computeBridgeSpokeRoutes 计算单个桥接节点应当放行的 AllowedIPs（整个桥接隧道网段 + 同桥其他节点暴露的内网网段）。
func computeBridgeSpokeRoutes(hub *model.Interface, peers []model.Peer, selfPeerID int64) []string {
	tunnelSubnet := ""
	hubHost := ""
	if len(hub.Addresses) > 0 {
		tunnelSubnet = subnetOf(hub.Addresses[0])
		if h := hostIP(hub.Addresses[0]); h != "" {
			hubHost = h + "/32"
		}
	}
	routes := []string{}
	seen := map[string]bool{}
	add := func(c string) {
		c = strings.TrimSpace(c)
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
		if other.ID == selfPeerID || !other.Enabled {
			continue
		}
		tIP, lans := splitTunnelAndLAN(other.AllowedIPs, tunnelSubnet)
		if tunnelSubnet == "" {
			add(tIP)
		}
		for _, lan := range lans {
			add(lan)
		}
	}
	return routes
}

// StartBridgeSync 启动后台定时同步循环：本机作为云端桥接接入节点（Spoke）时，
// 每 30 秒通过隧道向云端桥接中心拉取最新路由表，发现新增或删减内网网段时自动原地更新并收敛。
func (s *Service) StartBridgeSync(ctx context.Context) {
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.syncBridgeSpokesOnce(ctx)
		}
		ticker := time.NewTicker(bridgeSyncInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.syncBridgeSpokesOnce(ctx)
			}
		}
	}()
}

func (s *Service) syncBridgeSpokesOnce(ctx context.Context) {
	ifaces, err := s.Store.ListInterfaces(ctx)
	if err != nil {
		return
	}
	client := &http.Client{Timeout: bridgeSyncTimeout}
	changed := false
	for _, it := range ifaces {
		if !it.Enabled || it.EnableRelay || len(it.Addresses) == 0 {
			continue
		}
		myPub, err := wgkey.PublicKey(it.PrivateKey)
		if err != nil {
			continue
		}
		peers, err := s.Store.ListPeers(ctx, it.ID)
		if err != nil {
			continue
		}
		for i := range peers {
			p := &peers[i]
			if !p.Enabled || !strings.HasPrefix(p.Remark, BridgeSpokeRemark) {
				continue
			}
			baseURL := strings.TrimRight(s.Store.GetSetting(ctx, bridgeSyncURLKey(p.ID), ""), "/")
			if baseURL == "" {
				// 兼容旧版导入的节点：默认取隧道网段 .1 + 9090 端口
				if gw := deriveBridgeHubIP(it.Addresses[0]); gw != "" {
					baseURL = fmt.Sprintf("http://%s:9090", gw)
				}
			}
			if baseURL == "" {
				continue
			}
			sig := bridgeSyncSig(p.PublicKey, myPub, p.PresharedKey)
			endpoint := fmt.Sprintf("%s/api/v1/bridge/routes?pub=%s&sig=%s",
				baseURL, url.QueryEscape(myPub), url.QueryEscape(sig))
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
			if err != nil {
				continue
			}
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				continue
			}
			var payload struct {
				Code int `json:"code"`
				Data struct {
					AllowedIPs []string `json:"allowed_ips"`
				} `json:"data"`
			}
			if err := json.Unmarshal(body, &payload); err != nil || payload.Code != 0 || len(payload.Data.AllowedIPs) == 0 {
				continue
			}
			if stringSliceEqualUnordered(p.AllowedIPs, payload.Data.AllowedIPs) {
				continue
			}
			p.AllowedIPs = payload.Data.AllowedIPs
			p.ClientAllowedIPs = payload.Data.AllowedIPs
			if err := s.Store.UpdatePeer(ctx, p); err != nil {
				s.Log.Warn("自动同步云端桥接路由写库失败", "iface", it.Name, "err", err)
				continue
			}
			changed = true
			s.Log.Info("已自动同步云端桥接最新路由", "iface", it.Name, "allowed_ips", strings.Join(p.AllowedIPs, ", "))
		}
	}
	if changed && s.Core != nil {
		_, _ = s.Core.Reconcile(ctx)
	}
}

func deriveBridgeHubIP(cidr string) string {
	_, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return ""
	}
	ip4 := ipNet.IP.To4()
	if ip4 == nil {
		return ""
	}
	gw := make(net.IP, 4)
	copy(gw, ip4)
	gw[3] = 1
	return gw.String()
}

func stringSliceEqualUnordered(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	sa := append([]string(nil), a...)
	sb := append([]string(nil), b...)
	sort.Strings(sa)
	sort.Strings(sb)
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}
