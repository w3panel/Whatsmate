<script setup lang="ts">
import { ref, computed } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { toast } from '@/lib/toast'
import { MessageSquare } from '@/lib/icons'
import { useBranding } from '@/lib/branding'

const { t } = useI18n()
const branding = useBranding()
const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const organizationName = ref('')
const fullName = ref('')
const email = ref('')
const password = ref('')
const confirmPassword = ref('')
const isLoading = ref(false)

const organizationId = computed(() => (route.query.org as string) || '')

const handleRegister = async () => {
  if (!organizationId.value && !organizationName.value.trim()) {
    toast.error(t('auth.fillAllFields'))
    return
  }

  if (!fullName.value.trim() || !email.value.trim() || !password.value) {
    toast.error(t('auth.fillAllFields'))
    return
  }

  if (password.value !== confirmPassword.value) {
    toast.error(t('auth.passwordsMismatch'))
    return
  }

  if (password.value.length < 12) {
    toast.error(t('auth.passwordTooShort'))
    return
  }

  isLoading.value = true

  try {
    await authStore.register({
      full_name: fullName.value.trim(),
      email: email.value.trim(),
      password: password.value,
      ...(organizationId.value
        ? { organization_id: organizationId.value }
        : { organization_name: organizationName.value.trim() }),
    })
    toast.success(t('auth.registrationSuccess'))
    router.push('/')
  } catch (error: any) {
    const message = error.response?.data?.message || t('auth.registrationFailed')
    toast.error(message)
  } finally {
    isLoading.value = false
  }
}
</script>

<template>
  <main class="flex items-center justify-center h-screen scroll-y p-4">
    <div class="auth-panel">
        <article class="card">
          <header class="vstack gap-2 items-center align-center mb-6">
            <img v-if="branding.logo_url" :src="branding.logo_url" :alt="branding.name" height="48" />
            <MessageSquare v-else :size="32" />
            <h2>{{ $t('auth.createAccount') }}</h2>
            <p class="text-light">{{ $t('auth.createAccountDesc', { name: branding.name }) }}</p>
          </header>

          <form @submit.prevent="handleRegister">
            <label v-if="!organizationId" data-field>
              {{ $t('auth.workspaceName') }}
              <input
                id="organizationName"
                v-model="organizationName"
                type="text"
                :placeholder="$t('auth.workspaceNamePlaceholder')"
                :disabled="isLoading"
                autocomplete="organization"
              />
            </label>
            <label data-field>
              {{ $t('auth.fullName') }}
              <input
                id="fullName"
                v-model="fullName"
                type="text"
                :placeholder="$t('auth.fullNamePlaceholder')"
                :disabled="isLoading"
                autocomplete="name"
              />
            </label>
            <label data-field>
              {{ $t('common.email') }}
              <input
                id="email"
                v-model="email"
                type="email"
                :placeholder="$t('auth.emailPlaceholder')"
                :disabled="isLoading"
                autocomplete="email"
              />
            </label>
            <label data-field>
              {{ $t('auth.password') }}
              <input
                id="password"
                v-model="password"
                type="password"
                :placeholder="$t('auth.passwordMinLength')"
                :disabled="isLoading"
                autocomplete="new-password"
              />
            </label>
            <label data-field>
              {{ $t('auth.confirmPassword') }}
              <input
                id="confirmPassword"
                v-model="confirmPassword"
                type="password"
                :placeholder="$t('auth.confirmPasswordPlaceholder')"
                :disabled="isLoading"
                autocomplete="new-password"
              />
            </label>
            <button type="submit" class="w-100" :disabled="isLoading" :aria-busy="isLoading">
              {{ $t('auth.createAccountBtn') }}
            </button>
            <p class="text-light align-center mt-4">
              {{ $t('auth.alreadyHaveAccount') }}
              <RouterLink to="/login">{{ $t('auth.signIn') }}</RouterLink>
            </p>
          </form>
        </article>
    </div>
  </main>
</template>
