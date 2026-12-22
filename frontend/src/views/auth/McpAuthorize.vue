<template>
  <div class="min-h-screen bg-gradient-to-br from-gray-50 to-gray-100 dark:from-gray-900 dark:to-gray-800 flex items-center justify-center p-4">
    <main class="w-full max-w-md bg-white dark:bg-gray-800 rounded-2xl shadow-xl p-8 space-y-6">
      <div class="text-center space-y-4">
        <div class="h-16 w-16 mx-auto bg-gradient-to-br from-primary-400 to-primary-600 rounded-2xl flex items-center justify-center shadow-lg">
          <Icon icon="lucide:bot" class="h-8 w-8 text-white" />
        </div>
        <h1 class="text-2xl font-bold text-gray-900 dark:text-white break-words">
          {{ request ? t('mcp.consent.title', { client: request.client_name }) : t('mcp.consent.heading') }}
        </h1>
      </div>

      <p v-if="loading" role="status" class="text-center text-sm text-gray-600 dark:text-gray-400">{{ t('mcp.consent.loading') }}</p>

      <template v-else-if="error || !request.can_connect">
        <p role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error || t('mcp.consent.noRights') }}</p>
        <router-link to="/home" class="btn btn-secondary w-full justify-center">{{ t('errors.backHome') }}</router-link>
      </template>

      <template v-else>
        <div class="text-sm text-gray-700 dark:text-gray-300 space-y-3">
          <p>{{ t('mcp.consent.allows') }}</p>
          <ul class="list-disc ps-5 space-y-1">
            <li>{{ t('mcp.consent.read') }}</li>
            <li>{{ t('mcp.consent.publish') }}</li>
          </ul>
          <p>{{ t('mcp.consent.sameRights') }}</p>
        </div>

        <dl class="text-sm rounded-xl border border-gray-200 dark:border-gray-700 p-4 space-y-3">
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ t('mcp.consent.account') }}</dt>
            <dd class="font-medium text-gray-900 dark:text-white break-all">{{ authStore.user?.email || authStore.user?.username }}</dd>
          </div>
          <div>
            <dt class="text-gray-500 dark:text-gray-400">{{ t('mcp.consent.returnsTo') }}</dt>
            <dd class="font-medium text-gray-900 dark:text-white break-all" dir="ltr">{{ request.redirect_host }}</dd>
          </div>
        </dl>

        <p class="flex gap-2 text-sm text-amber-700 dark:text-amber-400">
          <Icon icon="lucide:triangle-alert" class="h-5 w-5 shrink-0" />
          <span>{{ request.local_app ? t('mcp.consent.checkLocal') : t('mcp.consent.checkHost') }}</span>
        </p>

        <div class="flex gap-3">
          <button type="button" class="btn btn-secondary flex-1 justify-center" :disabled="sending" @click="decide(false)">
            {{ t('mcp.consent.deny') }}
          </button>
          <button type="button" class="btn btn-primary flex-1 justify-center" :disabled="sending" @click="decide(true)">
            {{ t('mcp.consent.allow') }}
          </button>
        </div>
      </template>
    </main>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Icon } from '@iconify/vue'
import { useAuthStore } from '@/stores/auth'
import { mcpService } from '@/services/api'
import { apiErrorMessage } from '@/services/apiError'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const loading = ref(true)
const sending = ref(false)
const error = ref('')
const request = ref(null)

const fail = (err) => {
  // Session expirée : se reconnecter, puis revenir à cette demande
  if (err.response?.status === 401) {
    router.replace({ name: 'Login', query: { redirect: route.fullPath } })
    return
  }
  error.value = apiErrorMessage(err, t('mcp.consent.failed'))
}

onMounted(async () => {
  try {
    request.value = await mcpService.describeAuthorization(route.query)
  } catch (err) {
    fail(err)
  } finally {
    loading.value = false
  }
})

const decide = async (approve) => {
  sending.value = true
  try {
    const { redirect_to } = await mcpService.decideAuthorization({ ...route.query, approve })
    window.location.assign(redirect_to)
  } catch (err) {
    sending.value = false
    fail(err)
  }
}
</script>
