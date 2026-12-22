<template>
  <div>
    <div class="section-header">
      <Icon icon="lucide:bot" class="section-icon" />
      <h4 class="section-title">{{ t('mcp.settings.title') }}</h4>
    </div>

    <div class="space-y-4">
      <div class="flex items-center justify-between gap-4">
        <div>
          <label for="mcp_enabled" class="form-label">{{ t('mcp.settings.enabled') }}</label>
          <p class="form-help">{{ t('mcp.settings.enabledHelp') }}</p>
        </div>
        <label class="relative inline-flex items-center cursor-pointer">
          <input
            id="mcp_enabled"
            type="checkbox"
            class="sr-only peer"
            :checked="modelValue"
            @change="emit('update:modelValue', $event.target.checked)"
          />
          <div class="w-11 h-6 bg-gray-300 dark:bg-gray-700 peer-focus:outline-none peer-focus:ring-4 peer-focus:ring-green-800 rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:start-[2px] after:bg-white after:border-gray-300 after:border after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-green-600"></div>
        </label>
      </div>

      <template v-if="modelValue">
        <div v-if="url">
          <label for="mcp_url" class="form-label">{{ t('mcp.settings.url') }}</label>
          <div class="flex gap-2">
            <input id="mcp_url" :value="url" type="text" class="form-input" dir="ltr" readonly @focus="$event.target.select()" />
            <button type="button" class="btn btn-secondary" @click="copyUrl">{{ t('mcp.settings.copy') }}</button>
          </div>
          <p class="form-help">{{ t('mcp.settings.urlHelp') }}</p>
          <p v-if="urlMismatch" role="alert" class="mt-2 text-sm text-amber-700 dark:text-amber-400">
            {{ t('mcp.settings.urlMismatch', { origin: pageOrigin }) }}
          </p>
        </div>

        <div>
          <p class="form-label">{{ t('mcp.settings.connections') }}</p>
          <p v-if="loadError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ loadError }}</p>
          <p v-else-if="connections.length === 0" class="form-help">{{ t('mcp.settings.noConnection') }}</p>
          <ul v-else class="divide-y divide-gray-200 dark:divide-gray-700">
            <li v-for="conn in connections" :key="conn.id" class="flex items-center justify-between gap-4 py-3">
              <div class="min-w-0 text-sm">
                <p class="font-medium text-gray-900 dark:text-white truncate">{{ conn.client_name }}</p>
                <p class="text-gray-500 dark:text-gray-400 break-words">
                  {{ conn.email || conn.username }} ·
                  {{ conn.last_used_at ? t('mcp.settings.lastUsed', { date: formatDate(conn.last_used_at) }) : t('mcp.settings.neverUsed') }}
                </p>
              </div>
              <button type="button" class="btn btn-secondary shrink-0" @click="revoke(conn)">{{ t('mcp.settings.revoke') }}</button>
            </li>
          </ul>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Icon } from '@iconify/vue'
import { mcpService } from '@/services/api'
import { apiErrorMessage } from '@/services/apiError'
import { useAppStore } from '@/stores/app'
import { useConfirm } from '@/composables/useConfirm'

defineProps({ modelValue: { type: Boolean, required: true } })
const emit = defineEmits(['update:modelValue'])

const { t, locale } = useI18n()
const appStore = useAppStore()
const { confirm } = useConfirm()

const url = ref('')
const connections = ref([])
const loadError = ref('')
const pageOrigin = window.location.origin

// L'adresse vient de PUBLIC_URL : si elle diffère du site affiché, aucun assistant ne se connectera
const urlMismatch = computed(() => url.value && new URL(url.value).origin !== pageOrigin)

const formatDate = (value) =>
  new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))

const load = async () => {
  try {
    const data = await mcpService.getOverview()
    url.value = data.url
    connections.value = data.connections || []
    loadError.value = ''
  } catch (err) {
    loadError.value = apiErrorMessage(err, t('mcp.settings.loadError'))
  }
}
onMounted(load)

const copyUrl = async () => {
  try {
    await navigator.clipboard.writeText(url.value)
    appStore.showSuccess(t('mcp.settings.copied'))
  } catch {
    appStore.showError(t('mcp.settings.copyError'))
  }
}

const revoke = async (conn) => {
  const accepted = await confirm({
    message: t('mcp.settings.revokeConfirm', { client: conn.client_name, user: conn.email || conn.username }),
    confirmLabel: t('mcp.settings.revoke'),
    tone: 'danger',
  })
  if (!accepted) return
  try {
    await mcpService.revokeConnection(conn.id)
    appStore.showSuccess(t('mcp.settings.revoked'))
  } catch (err) {
    appStore.showError(apiErrorMessage(err, t('mcp.settings.revokeError')))
  }
  await load()
}
</script>
