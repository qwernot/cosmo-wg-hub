<template>
  <div class="bridge-page">
    <div class="page-head">
      <div>
        <h2 class="page-title">云端桥接中继（Hub-Spoke 多点组网）</h2>
        <p class="page-sub">
          在带公网 IP 的云服务器上创建「桥接中心」，多个纯内网节点直接导入邀请即可经云服务器中转互通，无需各端拥有公网 IP。
        </p>
      </div>
      <div class="page-actions">
        <el-button @click="loadHubs">刷新</el-button>
        <el-button type="primary" @click="hubDialogVisible = true">+ 创建云端桥接中心</el-button>
      </div>
    </div>

    <el-tabs v-model="activeTab" class="bridge-tabs">
      <!-- Tab 1: 云端桥接中心（Hub） -->
      <el-tab-pane label="作为云端桥接中心（服务端 / 云服务器）" name="hub">
        <el-alert
          title="适用场景：本机部署在云服务器或带公网 IP 的主机上，作为中转桥接中心，把家里、公司、手机等多个纯内网节点串成一张互通网络。"
          type="info"
          :closable="false"
          show-icon
          style="margin-bottom: 16px"
        />

        <el-empty v-if="hubs.length === 0" description="本机尚未创建云端桥接中心，点击右上角「创建云端桥接中心」一键开启" />

        <el-card v-for="hub in hubs" :key="hub.interface.id" shadow="never" class="hub-card">
          <template #header>
            <div class="hub-head">
              <div class="hub-title">
                <strong>{{ hub.interface.name }}</strong>
                <el-tag size="small" type="success" effect="plain">桥接中继已开启</el-tag>
                <el-tag size="small" type="info" effect="plain">隧道网段：{{ hub.tunnel_subnet }}</el-tag>
                <el-tag size="small" type="info" effect="plain">UDP 端口：{{ hub.interface.listen_port }}</el-tag>
                <el-tag v-if="hub.public_endpoint" size="small" effect="plain">公网地址：{{ hub.public_endpoint }}</el-tag>
                <el-tag v-else size="small" type="warning" effect="plain">未设置对外访问地址</el-tag>
              </div>
              <el-button type="primary" size="small" @click="openAddSpoke(hub)">+ 添加接入节点</el-button>
            </div>
          </template>

          <el-table :data="hub.spokes" size="small" empty-text="还没有接入节点，点击右侧「添加接入节点」生成纯内网接入邀请">
            <el-table-column prop="name" label="节点名称" min-width="130" />
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-tag size="small" :type="row.online ? 'success' : 'info'" effect="plain">
                  {{ row.online ? '在线' : '离线' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="tunnel_ip" label="桥接隧道 IP" width="140" />
            <el-table-column label="该节点暴露的内网网段" min-width="180">
              <template #default="{ row }">
                <template v-if="row.lan_subnets && row.lan_subnets.length">
                  <el-tag v-for="s in row.lan_subnets" :key="s" size="small" style="margin: 2px 4px 2px 0">{{ s }}</el-tag>
                </template>
                <span v-else style="opacity: 0.6">仅单机接入（无内网网段）</span>
              </template>
            </el-table-column>
            <el-table-column label="可互通的远端网段" min-width="200">
              <template #default="{ row }">
                <el-tag v-for="s in row.peer_subnets || []" :key="s" size="small" type="info" effect="plain" style="margin: 2px 4px 2px 0">
                  {{ s }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="210" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" size="small" :disabled="!row.has_managed_keys" @click="viewSpokeInvite(row.peer_id)">
                  查看/导出配置
                </el-button>
                <el-button link type="danger" size="small" @click="deleteSpoke(row)">
                  删除
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-tab-pane>

      <!-- Tab 2: 纯内网节点接入（Spoke） -->
      <el-tab-pane label="接入云端桥接中心（纯内网节点 / 客户端）" name="spoke">
        <el-card shadow="never" class="hub-card">
          <el-alert
            title="适用场景：本机位于纯内网（无公网 IP）。将云端桥接中心生成的「邀请 JSON」粘贴到下方并导入，本机将自动发起保活连接（Keepalive=25s）并开启内网转发。后续云端新增或删减其他内网节点时，本机会每 30 秒通过隧道自动同步最新路由，无需手动重新导入！"
            type="info"
            :closable="false"
            show-icon
            style="margin-bottom: 16px"
          />

          <el-form label-position="top">
            <el-form-item label="粘贴云端桥接邀请 JSON">
              <el-input
                v-model="importForm.invite_json"
                type="textarea"
                :rows="10"
                placeholder='{"kind": "wghub-bridge", ...}'
              />
            </el-form-item>
            <div class="import-opts">
              <el-form-item label="本机新建连接名（留空自动分配）">
                <el-input v-model="importForm.interface_name" placeholder="例如 wg-bridge" />
              </el-form-item>
              <el-form-item label="允许其他桥接节点访问本机所在局域网（自动 NAT）">
                <el-switch v-model="importForm.allow_lan" />
              </el-form-item>
            </div>
            <el-button type="primary" :loading="importing" @click="submitImport">导入并连接云端桥接中心</el-button>
          </el-form>
        </el-card>
      </el-tab-pane>
    </el-tabs>

    <!-- 创建桥接中心弹窗 -->
    <el-dialog v-model="hubDialogVisible" title="创建云端桥接中心" width="460px">
      <el-form :model="hubForm" label-position="top">
        <el-form-item label="接口名称（留空自动分配，如 wg0）">
          <el-input v-model="hubForm.name" placeholder="自动分配" />
        </el-form-item>
        <el-form-item label="桥接隧道网段（留空自动分配不冲突网段）">
          <el-input v-model="hubForm.address" placeholder="例如 10.20.0.1/24（可留空）" />
        </el-form-item>
        <el-form-item label="UDP 监听端口（留空自动分配，记得在云服务器安全组放行）">
          <el-input-number v-model="hubForm.listen_port" :min="0" :max="65535" style="width: 100%" />
        </el-form-item>
        <el-form-item label="同时允许访问本机（云服务器）所在内网">
          <el-switch v-model="hubForm.allow_lan" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="hubDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="creatingHub" @click="submitCreateHub">创建</el-button>
      </template>
    </el-dialog>

    <!-- 添加接入节点弹窗 -->
    <el-dialog v-model="spokeDialogVisible" :title="`向「${currentHub?.interface.name || ''}」添加接入节点`" width="480px">
      <el-form :model="spokeForm" label-position="top">
        <el-form-item label="节点名称（必填）">
          <el-input v-model="spokeForm.name" placeholder="例如：家里内网、公司内网、我的笔记本" />
        </el-form-item>
        <el-form-item label="该节点要暴露给其他节点的内网网段（每行一个 CIDR，纯客户端可留空）">
          <el-input
            v-model="spokeForm.lan_text"
            type="textarea"
            :rows="3"
            placeholder="例如：&#10;192.168.1.0/24"
          />
        </el-form-item>
        <el-form-item label="备注（可选）">
          <el-input v-model="spokeForm.remark" placeholder="例如：电信光猫后纯内网" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="spokeDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="addingSpoke" @click="submitAddSpoke">创建并生成邀请</el-button>
      </template>
    </el-dialog>

    <!-- 邀请展示弹窗 -->
    <el-dialog v-model="inviteDialogVisible" :title="`节点「${inviteResult?.spoke_name || ''}」接入配置`" width="640px">
      <template v-if="inviteResult">
        <el-alert
          v-for="(w, i) in inviteResult.warnings || []"
          :key="i"
          :title="w"
          type="warning"
          :closable="false"
          show-icon
          style="margin-bottom: 8px"
        />
        <el-tabs v-model="inviteTab">
          <el-tab-pane label="WG-Hub 桥接邀请 JSON（推荐，一键导入）" name="json">
            <el-input :model-value="inviteResult.invite_json" type="textarea" :rows="12" readonly />
            <div style="margin-top: 10px">
              <el-button type="primary" @click="copyText(inviteResult.invite_json)">复制邀请 JSON</el-button>
            </div>
          </el-tab-pane>
          <el-tab-pane label="标准 wg-quick 配置（手机/电脑/路由器通用）" name="conf">
            <div v-if="inviteQR" class="invite-qr-row">
              <img :src="inviteQR" alt="WireGuard 二维码" class="invite-qr-img" />
              <div class="invite-qr-tip">
                <strong>手机 WireGuard App 扫码即连</strong>
                <p>电脑 / 路由器可直接复制下方配置或下载 <code>.conf</code> 文件导入，连上云端桥接后即可访问所有已桥接的内网网段。</p>
              </div>
            </div>
            <el-input :model-value="inviteResult.peer_conf" type="textarea" :rows="10" readonly />
            <div style="margin-top: 10px; display: flex; gap: 8px">
              <el-button type="primary" @click="copyText(inviteResult.peer_conf)">复制 wg-quick 配置</el-button>
              <el-button @click="downloadConf(inviteResult.spoke_name, inviteResult.peer_conf)">下载 .conf 文件</el-button>
            </div>
          </el-tab-pane>
        </el-tabs>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import QRCode from 'qrcode'
import { api } from '@/api/client'
import { copyText as copyToClipboard } from '@/utils/clipboard'

const activeTab = ref('hub')
const hubs = ref<any[]>([])

const hubDialogVisible = ref(false)
const creatingHub = ref(false)
const hubForm = ref({ name: '', address: '', listen_port: 0, allow_lan: false })

const spokeDialogVisible = ref(false)
const addingSpoke = ref(false)
const currentHub = ref<any>(null)
const spokeForm = ref({ name: '', lan_text: '', remark: '' })

const inviteDialogVisible = ref(false)
const inviteTab = ref('json')
const inviteResult = ref<any>(null)
const inviteQR = ref('')

const importing = ref(false)
const importForm = ref({ invite_json: '', interface_name: '', allow_lan: true })

async function loadHubs() {
  try {
    hubs.value = (await api.get<any[]>('/bridge/hubs')) || []
  } catch (e: any) {
    ElMessage.error(e?.message || '加载桥接中心失败')
  }
}

async function submitCreateHub() {
  creatingHub.value = true
  try {
    await api.post('/bridge/hubs', hubForm.value)
    ElMessage.success('云端桥接中心已创建')
    hubDialogVisible.value = false
    hubForm.value = { name: '', address: '', listen_port: 0, allow_lan: false }
    await loadHubs()
  } catch (e: any) {
    ElMessage.error(e?.message || '创建失败')
  } finally {
    creatingHub.value = false
  }
}

function openAddSpoke(hub: any) {
  currentHub.value = hub
  spokeForm.value = { name: '', lan_text: '', remark: '' }
  spokeDialogVisible.value = true
}

async function openInviteDialog(res: any, preferConf = false) {
  inviteResult.value = res
  inviteTab.value = preferConf ? 'conf' : 'json'
  inviteQR.value = ''
  inviteDialogVisible.value = true
  if (res?.peer_conf) {
    try {
      inviteQR.value = await QRCode.toDataURL(res.peer_conf, { width: 176, margin: 1 })
    } catch {
      inviteQR.value = ''
    }
  }
}

async function submitAddSpoke() {
  if (!currentHub.value) return
  addingSpoke.value = true
  try {
    const lan_subnets = spokeForm.value.lan_text
      .split(/[\r\n,;]+/)
      .map((s) => s.trim())
      .filter(Boolean)
    const res = await api.post(`/bridge/hubs/${currentHub.value.interface.id}/spokes`, {
      name: spokeForm.value.name,
      lan_subnets,
      remark: spokeForm.value.remark,
    })
    spokeDialogVisible.value = false
    // 没有内网网段时通常是手机/电脑客户端，直接切到 wg-quick + 二维码标签页更顺手
    await openInviteDialog(res, lan_subnets.length === 0)
    ElMessage.success('节点已添加，所有同桥节点的互通路由已自动更新')
    await loadHubs()
  } catch (e: any) {
    ElMessage.error(e?.message || '添加节点失败')
  } finally {
    addingSpoke.value = false
  }
}

async function viewSpokeInvite(peerId: number) {
  try {
    const res = await api.get(`/bridge/spokes/${peerId}/invite`)
    await openInviteDialog(res, false)
  } catch (e: any) {
    ElMessage.error(e?.message || '获取邀请失败')
  }
}

async function deleteSpoke(row: any) {
  try {
    await ElMessageBox.confirm(`确认从桥接中心删除节点「${row.name}」？删除后该节点将立即断开。`, '删除节点', {
      type: 'warning',
    })
    await api.del(`/peers/${row.peer_id}`)
    ElMessage.success('已删除节点')
    await loadHubs()
  } catch (e: any) {
    if (e !== 'cancel') ElMessage.error(e?.message || '删除失败')
  }
}

function downloadConf(name: string, conf: string) {
  const safe = (name || 'bridge-node').replace(/[^\w.-]+/g, '_')
  const blob = new Blob([conf], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${safe}.conf`
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
}

async function submitImport() {
  if (!importForm.value.invite_json.trim()) {
    ElMessage.warning('请先粘贴邀请 JSON')
    return
  }
  importing.value = true
  try {
    const res = await api.post<any>('/bridge/import', importForm.value)
    if (res.updated) {
      ElMessage.success(`已同步云端桥接路由（连接 ${res.interface_name}）`)
    } else {
      ElMessage.success(`已成功接入云端桥接中心（新建连接 ${res.interface_name}）`)
    }
    importForm.value.invite_json = ''
  } catch (e: any) {
    ElMessage.error(e?.message || '导入失败')
  } finally {
    importing.value = false
  }
}

async function copyText(txt: string) {
  if (await copyToClipboard(txt)) {
    ElMessage.success('已复制到剪贴板')
    return
  }
  ElMessage.warning('复制失败，请手动选中复制')
}

onMounted(loadHubs)
</script>

<style scoped>
.invite-qr-row {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 12px;
  margin-bottom: 12px;
  border-radius: 12px;
  background: var(--el-fill-color-lighter);
}
.invite-qr-img {
  width: 148px;
  height: 148px;
  border-radius: 8px;
  background: #fff;
  padding: 6px;
  flex-shrink: 0;
}
.invite-qr-tip {
  font-size: 13px;
  line-height: 1.6;
}
.invite-qr-tip p {
  margin: 6px 0 0;
  opacity: 0.78;
}
.bridge-page {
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
.hub-card {
  border-radius: 12px;
  margin-bottom: 14px;
}
.hub-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.hub-title {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.import-opts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 16px;
  margin-bottom: 12px;
}
</style>
