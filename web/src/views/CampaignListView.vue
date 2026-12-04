<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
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

// progressText yuzdeyi asagi yuvarlar: bitmemis kampanya %100 gostermez.
function progressText(c: Campaign): string {
  if (!c.progress) return '\u2014'
  const { total, done } = c.progress
  return `%${total === 0 ? 100 : Math.floor((done * 100) / total)}`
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
  <main class="list">
    <div class="head">
      <h1>{{ t('list.title') }}</h1>
      <button v-if="showNew" type="button" class="primary" data-test="new-campaign" :disabled="creating" @click="create">
        + {{ t('list.new') }}
      </button>
    </div>
    <nav class="filters" :aria-label="t('list.filter')">
      <button
        v-for="f in filters"
        :key="f ?? 'all'"
        type="button"
        :class="{ active: filter === f }"
        :data-test="`filter-${f ?? 'all'}`"
        @click="choose(f)"
      >
        {{ f ? t(`status.${f}`) : t('list.all') }}
      </button>
    </nav>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <p v-if="!error && store.items.length === 0" class="muted">{{ t('list.empty') }}</p>
    <table v-else-if="store.items.length">
      <thead>
        <tr>
          <th>{{ t('list.name') }}</th>
          <th>{{ t('list.owner') }}</th>
          <th>{{ t('list.status') }}</th>
          <th>{{ t('list.audience') }}</th>
          <th>{{ t('list.progress') }}</th>
          <th>{{ t('list.updated') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="c in store.items" :key="c.id">
          <td><RouterLink :to="`/campaigns/${c.id}`">{{ c.name || t('list.untitled') }}</RouterLink></td>
          <td>{{ c.created_by_name }}</td>
          <td><span class="status" :class="c.status">{{ t(`status.${c.status}`) }}</span></td>
          <td>{{ audience(c) }}</td>
          <td :data-test="`progress-${c.id}`">{{ progressText(c) }}</td>
          <td>{{ when(c.updated_at) }}</td>
        </tr>
      </tbody>
    </table>
  </main>
</template>

<style scoped>
.list { padding: 24px; max-width: 1100px; margin: 0 auto; }
.head { display: flex; justify-content: space-between; align-items: center; }
.filters { display: flex; gap: 6px; margin: 12px 0; }
.filters button { padding: 4px 12px; border: 1px solid #d1d5db; background: #fff; border-radius: 999px; cursor: pointer; }
.filters .active { background: #eef2ff; border-color: #6366f1; }
table { width: 100%; border-collapse: collapse; background: #fff; }
th, td { text-align: left; padding: 8px 12px; border-bottom: 1px solid #e5e7eb; font-size: 14px; }
.status { font-size: 12px; padding: 2px 8px; border-radius: 999px; background: #f3f4f6; }
.status.pending_approval { background: #fef3c7; color: #92400e; }
.status.approved { background: #dcfce7; color: #166534; }
.status.rejected { background: #fee2e2; color: #991b1b; }
.status.sending { background: #dbeafe; color: #1e40af; }
.status.completed { background: #dcfce7; color: #166534; }
.primary { background: #4f46e5; color: #fff; border: 0; border-radius: 6px; padding: 8px 14px; cursor: pointer; }
.error { color: #b91c1c; }
.muted { color: #6b7280; }
</style>
