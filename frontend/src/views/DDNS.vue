<template>
  <div class="ddns-page">
    <div class="page-head">
      <div>
        <h2 class="page-title">DDNS 动态域名解析</h2>
        <p class="page-sub">
          内置 DDNS 引擎，支持阿里云、腾讯云、Cloudflare 等近 30 家 DNS 服务商；IPv4 / IPv6 变化时自动更新，并可一键同步到 WireGuard 对外访问地址。
        </p>
      </div>
      <div class="page-actions">
        <el-button :loading="running" @click="triggerRun(true)">立即检测并更新</el-button>
        <el-button type="primary" :loading="saving" @click="saveConfig">保存配置</el-button>
      </div>
    </div>

    <!-- 全局开关与状态 -->
    <el-card shadow="never" class="block-card">
      <div class="global-bar">
        <div class="global-item">
          <span class="label">启用内置 DDNS 定时任务</span>
          <el-switch v-model="config.enabled" />
        </div>
        <div class="global-item">
          <span class="label">检测间隔（秒）</span>
          <el-input-number v-model="config.interval_sec" :min="30" :max="86400" :step="30" size="small" />
        </div>
        <div class="global-item" style="margin-left: auto">
          <el-button type="primary" plain size="small" @click="addProfile">+ 新增 DDNS 任务</el-button>
        </div>
      </div>
    </el-card>

    <!-- 任务状态概览 -->
    <div v-if="statuses.length > 0" class="status-grid">
      <el-card v-for="st in statuses" :key="st.profile_id" shadow="never" class="status-card">
        <div class="status-top">
          <div class="status-name">{{ st.name }}</div>
          <el-tag size="small" :type="st.enabled ? 'success' : 'info'" effect="plain">
            {{ providerLabel(st.provider) }}
          </el-tag>
        </div>
        <div class="status-row">
          <span class="k">IPv4</span>
          <span class="v">{{ st.ipv4_addr || '—' }}</span>
          <el-tag size="small" :type="statusTagType(st.ipv4_status)" effect="plain">
            {{ statusLabel(st.ipv4_status) }}
          </el-tag>
        </div>
        <div class="status-row">
          <span class="k">IPv6</span>
          <span class="v mono">{{ st.ipv6_addr || '—' }}</span>
          <el-tag size="small" :type="statusTagType(st.ipv6_status)" effect="plain">
            {{ statusLabel(st.ipv6_status) }}
          </el-tag>
        </div>
        <div v-if="st.last_run_at" class="status-foot">
          上次检测：{{ formatTime(st.last_run_at) }}
        </div>
      </el-card>
    </div>

    <!-- 任务配置列表 -->
    <el-empty v-if="config.profiles.length === 0" description="尚未添加 DDNS 任务，点击右上角「新增 DDNS 任务」开始配置" />

    <el-card v-for="(p, idx) in config.profiles" :key="p.id || idx" shadow="never" class="block-card profile-card">
      <template #header>
        <div class="profile-head">
          <div style="display: flex; align-items: center; gap: 10px; flex-wrap: wrap">
            <el-switch v-model="p.enabled" />
            <el-input v-model="p.name" size="small" style="width: 200px" placeholder="任务名称（如：家里宽带）" />
            <el-select v-model="p.provider" size="small" filterable style="width: 220px" placeholder="选择 DNS 服务商">
              <el-option v-for="pm in providers" :key="pm.id" :label="pm.name" :value="pm.id" />
            </el-select>
          </div>
          <el-button type="danger" link size="small" @click="removeProfile(idx)">删除此任务</el-button>
        </div>
      </template>

      <el-alert
        v-if="providerMeta(p.provider)?.tip"
        :title="providerMeta(p.provider)?.tip"
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 14px"
      />

      <el-form label-position="top" class="profile-form">
        <div class="form-row">
          <el-form-item v-if="providerMeta(p.provider)?.needs_id !== false" :label="providerMeta(p.provider)?.id_label || 'ID / Key'">
            <el-input v-model="p.id_key" placeholder="请输入 API ID / AccessKey ID" />
          </el-form-item>
          <el-form-item :label="providerMeta(p.provider)?.secret_label || 'Secret / Token'">
            <el-input
              v-model="p.secret"
              type="password"
              show-password
              :placeholder="p.has_secret ? '已加密保存，留空则保持不变' : '请输入 API Secret / Token'"
            />
          </el-form-item>
          <el-form-item v-if="providerMeta(p.provider)?.needs_ext" :label="providerMeta(p.provider)?.ext_label || '扩展参数'">
            <el-input v-model="p.ext_param" placeholder="可选扩展参数" />
          </el-form-item>
          <el-form-item label="TTL（秒，可选）" style="max-width: 160px">
            <el-input v-model="p.ttl" placeholder="默认自动（如 600）" />
          </el-form-item>
        </div>

        <el-divider content-position="left">IPv4 记录（A 记录）</el-divider>
        <div class="ip-section">
          <div class="ip-toggle">
            <el-checkbox v-model="p.ipv4_enable">启用 IPv4 动态更新</el-checkbox>
            <el-radio-group v-if="p.ipv4_enable" v-model="p.ipv4_get_type" size="small">
              <el-radio-button value="url">公网接口获取</el-radio-button>
              <el-radio-button value="netInterface">本机网卡获取</el-radio-button>
              <el-radio-button value="cmd">命令行获取</el-radio-button>
            </el-radio-group>
          </div>
          <template v-if="p.ipv4_enable">
            <el-form-item v-if="p.ipv4_get_type === 'url'" label="IPv4 查询接口（逗号分隔多个备用）">
              <el-input v-model="p.ipv4_url" placeholder="https://myip.ipip.net, https://ddns.oray.com/checkip" />
            </el-form-item>
            <el-form-item v-else-if="p.ipv4_get_type === 'netInterface'" label="选择本机 IPv4 网卡">
              <el-select v-model="p.ipv4_net_interface" filterable allow-create placeholder="选择或输入网卡名" style="width: 100%">
                <el-option
                  v-for="nif in netInterfaces.ipv4"
                  :key="nif.name"
                  :label="`${nif.name} (${nif.address.join(', ')})`"
                  :value="nif.name"
                />
              </el-select>
            </el-form-item>
            <el-form-item v-else label="自定义获取 IPv4 的 Shell 命令">
              <el-input v-model="p.ipv4_cmd" placeholder="例如：curl -s4 https://api.ipify.org" />
            </el-form-item>

            <el-form-item label="IPv4 域名列表（每行一个，如 wg.example.com）">
              <el-input
                :model-value="(p.ipv4_domains || []).join('\n')"
                type="textarea"
                :rows="2"
                placeholder="wg.example.com"
                @update:model-value="(v: string) => (p.ipv4_domains = splitLines(v))"
              />
              <div v-if="(p.ipv4_domains || []).length > 0" class="domain-chips">
                <el-button
                  v-for="d in p.ipv4_domains"
                  :key="d"
                  size="small"
                  plain
                  type="primary"
                  @click="applyAsEndpoint(d)"
                >
                  设为 WG 对外地址：{{ d }}
                </el-button>
              </div>
            </el-form-item>
          </template>
        </div>

        <el-divider content-position="left">IPv6 记录（AAAA 记录）</el-divider>
        <div class="ip-section">
          <div class="ip-toggle">
            <el-checkbox v-model="p.ipv6_enable">启用 IPv6 动态更新</el-checkbox>
            <el-radio-group v-if="p.ipv6_enable" v-model="p.ipv6_get_type" size="small">
              <el-radio-button value="url">公网接口获取</el-radio-button>
              <el-radio-button value="netInterface">本机网卡获取</el-radio-button>
              <el-radio-button value="cmd">命令行获取</el-radio-button>
            </el-radio-group>
          </div>
          <template v-if="p.ipv6_enable">
            <el-form-item v-if="p.ipv6_get_type === 'url'" label="IPv6 查询接口（逗号分隔多个备用）">
              <el-input v-model="p.ipv6_url" placeholder="https://speed.neu6.edu.cn/getIP.php, https://6.ipw.cn" />
            </el-form-item>
            <el-form-item v-else-if="p.ipv6_get_type === 'netInterface'" label="选择本机 IPv6 网卡">
              <el-select v-model="p.ipv6_net_interface" filterable allow-create placeholder="选择或输入网卡名" style="width: 100%">
                <el-option
                  v-for="nif in netInterfaces.ipv6"
                  :key="nif.name"
                  :label="`${nif.name} (${nif.address.join(', ')})`"
                  :value="nif.name"
                />
              </el-select>
            </el-form-item>
            <el-form-item v-else label="自定义获取 IPv6 的 Shell 命令">
              <el-input v-model="p.ipv6_cmd" placeholder="例如：curl -s6 https://api6.ipify.org" />
            </el-form-item>

            <el-form-item label="IPv6 域名列表（每行一个，如 v6.example.com）">
              <el-input
                :model-value="(p.ipv6_domains || []).join('\n')"
                type="textarea"
                :rows="2"
                placeholder="v6.example.com"
                @update:model-value="(v: string) => (p.ipv6_domains = splitLines(v))"
              />
              <div v-if="(p.ipv6_domains || []).length > 0" class="domain-chips">
                <el-button
                  v-for="d in p.ipv6_domains"
                  :key="d"
                  size="small"
                  plain
                  type="primary"
                  @click="applyAsEndpoint(d)"
                >
                  设为 WG 对外地址：{{ d }}
                </el-button>
              </div>
            </el-form-item>
          </template>
        </div>
      </el-form>
    </el-card>

    <!-- 最近运行日志 -->
    <el-card shadow="never" class="block-card">
      <template #header>
        <div class="profile-head">
          <span>DDNS 最近更新日志</span>
          <el-button link size="small" @click="load">刷新日志</el-button>
        </div>
      </template>
      <div v-if="logs.length === 0" class="empty-log">暂无运行记录</div>
      <div v-else class="log-list">
        <div v-for="(item, idx) in logs" :key="idx" class="log-row">
          <span class="log-time">{{ formatTime(item.time) }}</span>
          <el-tag size="small" :type="item.level === 'error' ? 'danger' : item.level === 'ok' ? 'success' : 'info'" effect="plain">
            {{ item.profile }}
          </el-tag>
          <span class="log-msg">{{ item.message }}</span>
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '@/api/client'

interface DDNSProviderMeta {
  id: string
  name: string
  id_label: string
  secret_label: string
  needs_id: boolean
  needs_ext?: boolean
  ext_label?: string
  tip?: string
}

interface DDNSProfile {
  id: string
  name: string
  enabled: boolean
  provider: string
  id_key: string
  secret?: string
  has_secret?: boolean
  ext_param?: string
  ttl?: string
  ipv4_enable: boolean
  ipv4_get_type: string
  ipv4_url: string
  ipv4_net_interface: string
  ipv4_cmd: string
  ipv4_domains: string[]
  ipv6_enable: boolean
  ipv6_get_type: string
  ipv6_url: string
  ipv6_net_interface: string
  ipv6_reg: string
  ipv6_cmd: string
  ipv6_domains: string[]
}

interface DDNSConfig {
  enabled: boolean
  interval_sec: number
  profiles: DDNSProfile[]
}

interface DDNSStatus {
  profile_id: string
  name: string
  provider: string
  enabled: boolean
  ipv4_addr?: string
  ipv4_status: string
  ipv6_addr?: string
  ipv6_status: string
  last_run_at?: string
}

interface DDNSLog {
  time: string
  profile: string
  level: string
  message: string
}

interface NetIf {
  name: string
  address: string[]
}

const config = ref<DDNSConfig>({ enabled: false, interval_sec: 300, profiles: [] })
const statuses = ref<DDNSStatus[]>([])
const logs = ref<DDNSLog[]>([])
const providers = ref<DDNSProviderMeta[]>([])
const netInterfaces = ref<{ ipv4: NetIf[]; ipv6: NetIf[] }>({ ipv4: [], ipv6: [] })
const saving = ref(false)
const running = ref(false)

async function load() {
  try {
    const res = await api.get<any>('/ddns')
    config.value = res.config || { enabled: false, interval_sec: 300, profiles: [] }
    statuses.value = res.statuses || []
    logs.value = res.logs || []
    providers.value = res.providers || []
    netInterfaces.value = res.net_interfaces || { ipv4: [], ipv6: [] }
    running.value = !!res.running
  } catch (e: any) {
    ElMessage.error(e?.message || '加载 DDNS 配置失败')
  }
}

function addProfile() {
  config.value.profiles.push({
    id: '',
    name: `DDNS 任务 ${config.value.profiles.length + 1}`,
    enabled: true,
    provider: 'alidns',
    id_key: '',
    secret: '',
    ttl: '',
    ipv4_enable: true,
    ipv4_get_type: 'url',
    ipv4_url: 'https://myip.ipip.net, https://ddns.oray.com/checkip, https://ip.3322.net',
    ipv4_net_interface: '',
    ipv4_cmd: '',
    ipv4_domains: [],
    ipv6_enable: false,
    ipv6_get_type: 'url',
    ipv6_url: 'https://speed.neu6.edu.cn/getIP.php, https://v6.ident.me, https://6.ipw.cn',
    ipv6_net_interface: '',
    ipv6_reg: '',
    ipv6_cmd: '',
    ipv6_domains: [],
  })
}

function removeProfile(idx: number) {
  config.value.profiles.splice(idx, 1)
}

async function saveConfig() {
  saving.value = true
  try {
    await api.put('/ddns', config.value)
    ElMessage.success('DDNS 配置已保存')
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function triggerRun(force: boolean) {
  running.value = true
  try {
    await api.post('/ddns/run', { force })
    ElMessage.success('已触发 DDNS 检测更新，请稍后查看状态与日志')
    setTimeout(() => {
      load()
    }, 2500)
  } catch (e: any) {
    ElMessage.error(e?.message || '触发更新失败')
    running.value = false
  }
}

async function applyAsEndpoint(domain: string) {
  try {
    const { value } = await ElMessageBox.prompt(
      `将「${domain}」设为 WireGuard 对外访问地址。可选填公网端口号（留空则仅填域名，由各连接自动拼端口）：`,
      '设为 WireGuard 对外地址',
      { inputPlaceholder: '例如 51820（可留空）', confirmButtonText: '确定', cancelButtonText: '取消' },
    )
    const port = value && value.trim() ? Number(value.trim()) : 0
    const res = await api.post<{ server_endpoint: string }>('/ddns/apply-endpoint', { domain, port })
    ElMessage.success(`已将 WireGuard 对外访问地址更新为：${res.server_endpoint}`)
  } catch {
    /* 取消 */
  }
}

function splitLines(v: string): string[] {
  return v
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function providerMeta(id: string) {
  return providers.value.find((p) => p.id === id)
}

function providerLabel(id: string) {
  return providerMeta(id)?.name || id
}

function statusLabel(st: string) {
  switch (st) {
    case 'updated':
      return '已更新'
    case 'unchanged':
      return '正常'
    case 'failed':
      return '失败'
    case 'pending':
      return '待检测'
    default:
      return '未启用'
  }
}

function statusTagType(st: string) {
  switch (st) {
    case 'updated':
      return 'success'
    case 'unchanged':
      return 'primary'
    case 'failed':
      return 'danger'
    default:
      return 'info'
  }
}

function formatTime(iso: string) {
  try {
    return new Date(iso).toLocaleString()
  } catch {
    return iso
  }
}

onMounted(load)
</script>

<style scoped>
.ddns-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.page-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  flex-wrap: wrap;
}
.page-title {
  margin: 0;
  font-size: 20px;
}
.page-sub {
  margin: 4px 0 0;
  font-size: 13px;
  opacity: 0.72;
}
.page-actions {
  display: flex;
  gap: 8px;
}
.block-card {
  border-radius: 12px;
}
.global-bar {
  display: flex;
  align-items: center;
  gap: 24px;
  flex-wrap: wrap;
}
.global-item {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
}
.status-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 12px;
}
.status-card {
  border-radius: 12px;
}
.status-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 10px;
}
.status-name {
  font-weight: 600;
}
.status-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  font-size: 13px;
}
.status-row .k {
  opacity: 0.7;
  width: 36px;
}
.status-row .v {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.status-foot {
  margin-top: 8px;
  font-size: 12px;
  opacity: 0.65;
}
.profile-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
}
.ip-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ip-toggle {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
}
.domain-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 8px;
}
.empty-log {
  font-size: 13px;
  opacity: 0.6;
  padding: 12px 0;
}
.log-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 320px;
  overflow-y: auto;
}
.log-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  flex-wrap: wrap;
}
.log-time {
  font-family: monospace;
  font-size: 12px;
  opacity: 0.7;
}
.mono {
  font-family: monospace;
}
</style>
