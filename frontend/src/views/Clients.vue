<template>
  <div class="clients-page">
    <div class="page-head">
      <div>
        <h2 class="page-title">客户端连接（主动连外部服务端）</h2>
        <p class="page-sub">
          将本机作为 WireGuard 客户端，主动连接 RouterOS、OpenWrt 或其他公网 WireGuard 服务端；自动配置客户端路由表与 NAT 保活，不干扰本机默认上网。
        </p>
      </div>
      <div class="page-actions">
        <el-button @click="load">刷新</el-button>
        <el-button v-if="session.can('iface.write')" plain type="primary" @click="openManual()">手动新建</el-button>
        <el-button v-if="session.can('iface.write')" type="primary" @click="importVisible = true">+ 导入 .conf 配置</el-button>
      </div>
    </div>

    <el-card shadow="never" class="block-card">
      <el-table :data="clients" v-loading="loading" empty-text="尚未添加客户端连接，点击右上角「+ 导入 .conf 配置」即可粘贴外部 WireGuard 配置一键连接">
        <el-table-column label="名称 / 网卡" min-width="150">
          <template #default="{ row }">
            <div style="font-weight: 600">{{ row.name }}</div>
            <div style="font-size: 12px; opacity: 0.65">{{ row.interface_name }} · MTU {{ row.mtu }}</div>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="130">
          <template #default="{ row }">
            <el-tag v-if="!row.enabled" size="small" type="info" effect="plain">已停用</el-tag>
            <el-tag v-else-if="row.online" size="small" type="success" effect="plain">在线</el-tag>
            <el-tag v-else size="small" type="warning" effect="plain">等待握手</el-tag>
            <div v-if="row.last_handshake" style="font-size: 11px; opacity: 0.65; margin-top: 2px">
              {{ formatTime(row.last_handshake) }}
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="endpoint" label="对端服务端地址" min-width="200">
          <template #default="{ row }">
            <span class="mono">{{ row.endpoint || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="本机隧道 IP" min-width="140">
          <template #default="{ row }">
            <span class="mono">{{ (row.local_addresses || []).join(', ') || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="可访问远端网段" min-width="200">
          <template #default="{ row }">
            <el-tag
              v-for="cidr in row.allowed_ips || []"
              :key="cidr"
              size="small"
              type="info"
              effect="plain"
              style="margin: 2px 4px 2px 0"
            >
              {{ cidr }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="累计流量" width="150">
          <template #default="{ row }">
            <span class="mono" style="font-size: 12px">
              ↓{{ formatBytes(row.rx_bytes) }} ↑{{ formatBytes(row.tx_bytes) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="190" fixed="right">
          <template #default="{ row }">
            <el-switch
              v-if="session.can('iface.write')"
              :model-value="row.enabled"
              size="small"
              style="margin-right: 10px"
              @change="(v: any) => toggleClient(row, !!v)"
            />
            <el-button v-if="session.can('iface.write')" link type="primary" size="small" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button v-if="session.can('iface.write')" link type="danger" size="small" @click="removeClient(row)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 导入 .conf 弹窗 -->
    <el-dialog v-model="importVisible" title="导入 WireGuard 客户端配置（.conf）" width="600px">
      <el-alert
        title="直接粘贴对方给你的完整 WireGuard 客户端配置（包含 [Interface] 和 [Peer]）。系统会自动开启客户端策略路由与 25 秒保活，并自动适配 /32 单主机掩码。"
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 14px"
      />
      <el-form :model="importForm" label-position="top">
        <div class="form-grid">
          <el-form-item label="备注名称（可选，如：公司 ROS）">
            <el-input v-model="importForm.name" placeholder="留空则使用对端地址" />
          </el-form-item>
          <el-form-item label="网卡名称（留空自动分配 wgX）">
            <el-input v-model="importForm.interface_name" placeholder="例如 ros 或留空自动分配" />
          </el-form-item>
        </div>
        <el-form-item label="粘贴 .conf 文本内容（或点击下方选择文件）">
          <el-input
            v-model="importForm.conf_text"
            type="textarea"
            :rows="10"
            placeholder="[Interface]&#10;PrivateKey = ...&#10;Address = 10.77.69.2/32&#10;&#10;[Peer]&#10;PublicKey = ...&#10;Endpoint = example.com:51820&#10;AllowedIPs = 10.77.69.0/24, 192.168.6.0/24"
          />
        </el-form-item>
        <div style="display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px">
          <el-upload :show-file-list="false" :before-upload="onFileSelect" accept=".conf,.txt">
            <el-button size="small">从本地选择 .conf 文件</el-button>
          </el-upload>
          <el-checkbox v-model="importForm.allow_lan">允许对端经本机访问本机局域网（自动 NAT）</el-checkbox>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="importVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitImport">导入并连接</el-button>
      </template>
    </el-dialog>

    <!-- 手动新建 / 编辑弹窗 -->
    <el-dialog v-model="manualVisible" :title="editingId ? '编辑客户端连接' : '手动新建客户端连接'" width="580px">
      <el-form :model="manualForm" label-position="top">
        <div class="form-grid">
          <el-form-item label="连接备注名">
            <el-input v-model="manualForm.name" placeholder="例如：家里的 ROS" />
          </el-form-item>
          <el-form-item label="虚拟网卡名（小写字母开头，如 ros、wg0）">
            <el-input v-model="manualForm.interface_name" placeholder="留空自动分配，修改后自动重建网卡" />
          </el-form-item>
        </div>
        <div class="form-grid">
          <el-form-item label="对端服务端地址（Endpoint）">
            <el-input v-model="manualForm.endpoint" placeholder="例如 ros.example.com:51820 或 [2409:...]:51820" />
          </el-form-item>
          <el-form-item label="本机隧道 IP（Address）">
            <el-input v-model="manualForm.local_addr" placeholder="例如 10.77.69.2/24" />
          </el-form-item>
        </div>
        <el-form-item v-if="!editingId" label="本机私钥（PrivateKey，留空自动生成）">
          <el-input v-model="manualForm.private_key" type="password" show-password placeholder="粘贴对方分配的客户端私钥" />
        </el-form-item>
        <el-form-item label="对端服务端公钥（PublicKey）">
          <el-input v-model="manualForm.server_public_key" placeholder="对端 WireGuard 服务端公钥" />
        </el-form-item>
        <el-form-item v-if="!editingId" label="预共享密钥（PresharedKey，可选）">
          <el-input v-model="manualForm.preshared_key" type="password" show-password placeholder="如服务端未启用可留空" />
        </el-form-item>
        <el-form-item label="可访问的远端网段（AllowedIPs，逗号或换行分隔）">
          <el-input v-model="manualForm.allowed_text" placeholder="10.77.69.0/24, 192.168.6.0/24" />
        </el-form-item>
        <div class="form-grid">
          <el-form-item label="MTU">
            <el-input-number v-model="manualForm.mtu" :min="500" :max="1500" style="width: 100%" />
          </el-form-item>
          <el-form-item label="NAT 保活间隔（秒）">
            <el-input-number v-model="manualForm.keepalive" :min="5" :max="300" style="width: 100%" />
          </el-form-item>
        </div>
        <el-checkbox v-model="manualForm.allow_lan">允许对端经本机访问本机局域网（自动 NAT）</el-checkbox>
      </el-form>
      <template #footer>
        <el-button @click="manualVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitManual">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '@/api/client'
import { useSession } from '@/stores/session'
import { formatBytes } from '@/utils/format'

const session = useSession()
const clients = ref<any[]>([])
const loading = ref(false)
const submitting = ref(false)

const importVisible = ref(false)
const importForm = ref({ name: '', interface_name: '', conf_text: '', allow_lan: true })

const manualVisible = ref(false)
const editingId = ref<number | null>(null)
const manualForm = ref({
  name: '',
  interface_name: '',
  private_key: '',
  local_addr: '',
  server_public_key: '',
  preshared_key: '',
  endpoint: '',
  allowed_text: '',
  mtu: 1380,
  keepalive: 25,
  allow_lan: true,
})

async function load() {
  loading.value = true
  try {
    clients.value = (await api.get<any[]>('/clients')) || []
  } catch (e: any) {
    ElMessage.error(e?.message || '加载客户端连接失败')
  } finally {
    loading.value = false
  }
}

function onFileSelect(file: File) {
  const reader = new FileReader()
  reader.onload = () => {
    importForm.value.conf_text = String(reader.result || '')
    if (!importForm.value.name) {
      importForm.value.name = file.name.replace(/\.conf$/i, '')
    }
  }
  reader.readAsText(file)
  return false
}

async function submitImport() {
  if (!importForm.value.conf_text.trim()) {
    ElMessage.warning('请先粘贴或选择 .conf 配置')
    return
  }
  submitting.value = true
  try {
    await api.post('/clients/import', importForm.value)
    ElMessage.success('客户端连接已创建并开始握手')
    importVisible.value = false
    importForm.value = { name: '', interface_name: '', conf_text: '', allow_lan: true }
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '导入失败')
  } finally {
    submitting.value = false
  }
}

function openManual() {
  editingId.value = null
  manualForm.value = {
    name: '',
    interface_name: '',
    private_key: '',
    local_addr: '',
    server_public_key: '',
    preshared_key: '',
    endpoint: '',
    allowed_text: '',
    mtu: 1380,
    keepalive: 25,
    allow_lan: true,
  }
  manualVisible.value = true
}

function openEdit(row: any) {
  editingId.value = row.interface_id
  manualForm.value = {
    name: row.name || '',
    interface_name: row.interface_name || '',
    private_key: '',
    local_addr: (row.local_addresses || []).join(', '),
    server_public_key: row.server_public_key || '',
    preshared_key: '',
    endpoint: row.endpoint || '',
    allowed_text: (row.allowed_ips || []).join(', '),
    mtu: row.mtu || 1380,
    keepalive: row.persistent_keepalive || 25,
    allow_lan: !!row.allow_lan,
  }
  manualVisible.value = true
}

async function submitManual() {
  submitting.value = true
  try {
    const payload = {
      name: manualForm.value.name,
      interface_name: manualForm.value.interface_name,
      private_key: manualForm.value.private_key,
      local_addresses: manualForm.value.local_addr
        .split(/[\r\n,;]+/)
        .map((s) => s.trim())
        .filter(Boolean),
      server_public_key: manualForm.value.server_public_key,
      preshared_key: manualForm.value.preshared_key,
      endpoint: manualForm.value.endpoint,
      allowed_ips: manualForm.value.allowed_text
        .split(/[\r\n,;]+/)
        .map((s) => s.trim())
        .filter(Boolean),
      mtu: manualForm.value.mtu,
      persistent_keepalive: manualForm.value.keepalive,
      allow_lan: manualForm.value.allow_lan,
    }
    if (editingId.value) {
      await api.patch(`/clients/${editingId.value}`, payload)
      ElMessage.success('客户端连接已更新')
    } else {
      await api.post('/clients', payload)
      ElMessage.success('客户端连接已创建')
    }
    manualVisible.value = false
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    submitting.value = false
  }
}

async function toggleClient(row: any, enabled: boolean) {
  try {
    await api.post(`/interfaces/${row.interface_id}/toggle`, { enabled })
    row.enabled = enabled
    ElMessage.success(enabled ? '已启用连接' : '已停用连接')
  } catch (e: any) {
    ElMessage.error(e?.message || '切换失败')
  }
}

async function removeClient(row: any) {
  try {
    await ElMessageBox.confirm(`确认删除客户端连接「${row.name}（${row.interface_name}）」？`, '删除确认', {
      type: 'warning',
    })
    await api.del(`/interfaces/${row.interface_id}`)
    ElMessage.success('已删除')
    await load()
  } catch {
    /* 取消 */
  }
}

function formatTime(iso: string) {
  try {
    return new Date(iso).toLocaleTimeString()
  } catch {
    return iso
  }
}

onMounted(load)
</script>

<style scoped>
.clients-page {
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
  border-radius: 18px;
}
.form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
}
.mono {
  font-family: var(--mono-font, monospace);
}
</style>
