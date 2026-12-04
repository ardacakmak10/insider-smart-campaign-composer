<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import StatusBadge from '../components/StatusBadge.vue'
import { errorText, t } from '../i18n'
import { canCreate } from '../permissions'
import { useAuthStore } from '../stores/auth'
import { useCampaignsStore, type Campaign, type Channel, type Status } from '../stores/campaigns'

const store = useCampaignsStore()
const auth = useAuthStore()
const router = useRouter()

const filters: (Status | null)[] = [null, 'draft', 'pending_approval', 'approved', 'rejected']
const filter = ref<Status | null>(null)
const error = ref<string | null>(null)
const creating = ref(false)

const showNew = computed(() => auth.user !== null && canCreate(auth.user))

async function load() {
  error.value = null
  try {
    await store.list(filter.value ?? undefined)
  } catch (e) {
    error.value = errorText(e)
  }
}

function choose(f: Status | null) {
  filter.value = f
  void load()
}

async function create() {
  creating.value = true
  error.value = null
  try {
    const c = await store.create(['sms', 'email'])
    await router.push(`/campaigns/${c.id}`)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    creating.value = false
  }
}

function audience(c: Campaign): string {
  if (!c.audience) return '-'
  return c.channels
    .map((ch: Channel) => `${t(`channels.${ch}`)} ${c.audience?.channels[ch]?.eligible ?? 0}`)
    .join(' \u00b7 ')
}

// percent yuzdeyi asagi yuvarlar: bitmemis kampanya %100 gostermez.
function percent(c: Campaign): number | null {
  if (!c.progress) return null
  const { total, done } = c.progress
  return total === 0 ? 100 : Math.floor((done * 100) / total)
}

const when = (iso: string) =>
  new Date(iso).toLocaleString('tr-TR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })

onMounted(() => {
  store.startPolling()
  void load()
})
onBeforeUnmount(() => store.stopPolling())
</script>

<template>
  <main class="mx-auto max-w-5xl px-6 py-8">
    <div class="flex items-center justify-between gap-4">
      <h1 class="text-xl font-semibold">{{ t('list.title') }}</h1>
      <button v-if="showNew" type="button" class="btn btn-primary" data-test="new-campaign" :disabled="creating" @click="create">
        + {{ t('list.new') }}
      </button>
    </div>
    <nav class="mt-5 inline-flex flex-wrap gap-1 rounded-lg bg-slate-100 p-1" :aria-label="t('list.filter')">
      <button
        v-for="f in filters"
        :key="f ?? 'all'"
        type="button"
        class="min-h-8 cursor-pointer rounded-md px-3 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500"
        :class="filter === f ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900'"
        :aria-pressed="filter === f"
        :data-test="`filter-${f ?? 'all'}`"
        @click="choose(f)"
      >
        {{ f ? t(`status.${f}`) : t('list.all') }}
      </button>
    </nav>
    <p v-if="error" role="alert" class="mt-4 text-sm text-rose-700">{{ error }}</p>
    <div v-if="!error && store.items.length === 0" class="card mt-5 px-6 py-12 text-center text-sm text-slate-500">
      {{ t('list.empty') }}
    </div>
    <div v-else-if="store.items.length" class="card mt-5 overflow-x-auto">
      <table class="w-full text-left text-sm">
        <thead class="border-b border-slate-200 text-xs font-medium tracking-wide text-slate-500 uppercase">
          <tr>
            <th class="px-4 py-3">{{ t('list.name') }}</th>
            <th class="px-4 py-3">{{ t('list.owner') }}</th>
            <th class="px-4 py-3">{{ t('list.status') }}</th>
            <th class="px-4 py-3">{{ t('list.audience') }}</th>
            <th class="px-4 py-3">{{ t('list.progress') }}</th>
            <th class="px-4 py-3">{{ t('list.updated') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr v-for="c in store.items" :key="c.id" class="transition-colors hover:bg-slate-50">
            <td class="px-4 py-3">
              <RouterLink :to="`/campaigns/${c.id}`" class="link font-medium">{{ c.name || t('list.untitled') }}</RouterLink>
            </td>
            <td class="px-4 py-3 text-slate-600">{{ c.created_by_name }}</td>
            <td class="px-4 py-3"><StatusBadge :status="c.status" /></td>
            <td class="px-4 py-3 text-slate-600 tabular-nums">{{ audience(c) }}</td>
            <td class="px-4 py-3" :data-test="`progress-${c.id}`">
              <span v-if="percent(c) === null" class="text-slate-400">&#8212;</span>
              <span v-else class="flex items-center gap-2">
                <span class="h-1.5 w-16 overflow-hidden rounded-full bg-slate-200" aria-hidden="true">
                  <span class="block h-full rounded-full bg-indigo-500" :style="{ width: `${percent(c)}%` }" />
                </span>
                <span class="text-slate-600 tabular-nums">%{{ percent(c) }}</span>
              </span>
            </td>
            <td class="px-4 py-3 whitespace-nowrap text-slate-500 tabular-nums">{{ when(c.updated_at) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </main>
</template>
