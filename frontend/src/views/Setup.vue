<template>
  <div class="wghub-auth-page">
    <div class="wghub-auth-glow wghub-auth-glow-a" aria-hidden="true" />
    <div class="wghub-auth-glow wghub-auth-glow-b" aria-hidden="true" />

    <div class="wghub-auth-shell">
      <div class="wghub-auth-head">
        <img :src="logoUrl" alt="" class="wghub-auth-logo" />
        <div>
          <div class="wghub-auth-brand">WG-Hub 组网控制台</div>
          <div class="wghub-auth-sub">
            {{ code ? '最后一步：保存应急安全码' : '首次使用，请创建管理员账号' }}
          </div>
        </div>
      </div>

      <!-- ============ 第一步：创建管理员账号 ============ -->
      <template v-if="!code">
        <el-form :model="form" label-position="top">
          <el-form-item label="登录账号">
            <el-input v-model="form.username" size="large" placeholder="例如 admin" autofocus />
          </el-form-item>
          <el-form-item label="登录密码">
            <el-input v-model="form.password" size="large" type="password" show-password placeholder="至少 8 位" />
          </el-form-item>
          <el-form-item label="再输入一次密码">
            <el-input
              v-model="form.confirm"
              size="large"
              type="password"
              show-password
              placeholder="再次输入密码"
              @keyup.enter="submit"
            />
          </el-form-item>
          <div class="wghub-auth-hint">
            初始化后可随时在「系统设置 → 账号管理」中开启两步验证（TOTP）或新增运维/只读账号。
          </div>
        </el-form>

        <el-alert
          v-if="error"
          :title="error"
          type="error"
          :closable="false"
          show-icon
          style="margin-bottom: 12px"
        />
        <el-button type="primary" size="large" class="wghub-auth-submit" :loading="loading" @click="submit">
          创建并进入
        </el-button>
      </template>

      <!-- ============ 第二步：把应急安全码交给用户（必须确认保存才放行） ============ -->
      <template v-else>
        <el-alert v-if="codeError" type="warning" :closable="false" show-icon style="margin-bottom: 12px">
          <template #title>{{ codeError }}</template>
        </el-alert>

        <SecurityCodeBlock v-if="code" :code="code" />

        <div class="wghub-auth-hint">
          它能做什么：{{ method === 'gateway' ? '系统入口打不开时' : '管理员忘记密码、手机丢失且恢复码也遗失、或界面根本打不开时' }}，
          在登录页点「应急登录」输入它即可进入，并设置或重置密码、关闭二次验证。
        </div>
        <div class="wghub-auth-hint">
          请注意：<strong>只能使用一次</strong>，用过之后系统会立即作废它并下发新的一码；
          系统只保存它的哈希，明文无法再次查看，我们也无法帮你找回。请离线保存（密码管理器或纸质），
          不要截图转发或上传网盘。
        </div>

        <el-checkbox v-if="code" v-model="saved" style="margin: 10px 0 12px">
          我已妥善保存这枚安全码
        </el-checkbox>
        <el-button
          type="primary"
          size="large"
          class="wghub-auth-submit"
          :disabled="!!code && !saved"
          @click="enter"
        >
          进入控制台
        </el-button>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { CircleCheck, Key, Monitor } from '@element-plus/icons-vue'
import { useSession } from '@/stores/session'
import { useRealtime } from '@/stores/realtime'
import SecurityCodeBlock from '@/components/SecurityCodeBlock.vue'
import logoUrl from '@/assets/app-icon.svg'

const router = useRouter()
const session = useSession()
const realtime = useRealtime()
const loading = ref(false)
const error = ref('')
const form = reactive({ username: '', password: '', confirm: '' })

/** 初始化成功后拿到的应急安全码；非空即进入第二步。 */
const code = ref('')
const codeError = ref('')
const saved = ref(false)

/**
 * 进入方式：password = 建本地账号（等于保留一条不依赖系统入口的退路）；
 * gateway = 不建账号、完全交给系统身份。
 * 只有本次请求确实带着可核验的系统身份时才让选（否则选了也进不去，见后端 setupGatewayOnly）。
 */
const method = ref<'password' | 'gateway'>('password')
const gatewayAvailable = computed(() => !!session.gatewayUser)
const gatewayName = computed(() => session.gatewayUser?.username || '')

async function submit() {
  error.value = ''
  if (method.value === 'password') {
    if (!form.username || !form.password) {
      error.value = '请填写用户名与密码'
      return
    }
    if (form.password !== form.confirm) {
      error.value = '两次输入的密码不一致'
      return
    }
  }
  loading.value = true
  try {
    const res =
      method.value === 'gateway'
        ? await session.setupWithGateway()
        : await session.setup(form.username, form.password)
    code.value = res.securityCode
    codeError.value = res.securityCodeError
    // 安全码生成失败时没有东西可保存，直接放行，不把用户卡在这一步。
    if (!res.securityCode) enter()
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function enter() {
  realtime.connect()
  router.replace('/dashboard')
}
</script>
