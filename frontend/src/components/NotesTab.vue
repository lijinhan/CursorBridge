<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { Call } from "@wailsio/runtime";
import { t } from "../i18n";

const notes = ref<Record<string,string>>({});
const selected = ref("");
const title = ref("");
const text = ref("");
const busy = ref(false);
const error = ref("");
const dirty = computed(() => title.value !== selected.value ||
  text.value !== (selected.value ? notes.value[selected.value] : ""));

function select(name: string, force = false) {
  if (!force && dirty.value && !confirm(t("notes.discard"))) return;
  title.value = selected.value = name;
  text.value = name ? notes.value[name] : "";
  error.value = "";
}

async function update(action: "ListNotes" | "SaveNote" | "DeleteNote") {
  if (busy.value) return;
  if (action === "DeleteNote" && !confirm(t("notes.delete"))) return;
  const args = action === "SaveNote" ? [selected.value, title.value.trim(), text.value]
    : action === "DeleteNote" ? [selected.value] : [];
  busy.value = true;
  try {
    notes.value = await Call.ByName("cursorbridge/internal/bridge.ProxyService." + action, ...args);
    select(action === "SaveNote" ? title.value.trim() : "", true);
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
  }
}
onMounted(() => update("ListNotes"));
</script>

<template>
  <section class="notes">
    <aside>
      <button class="btn btn-primary" :disabled="busy" @click="select('')">{{ t('notes.add') }}</button>
      <button v-for="name in Object.keys(notes).sort()" :key="name" class="btn btn-ghost"
        :disabled="busy" :aria-pressed="selected === name" @click="select(name)">{{ name }}</button>
    </aside>
    <form @submit.prevent="update('SaveNote')">
      <input v-model="title" :disabled="busy" :placeholder="t('notes.title')" :aria-label="t('notes.title')" />
      <textarea v-model="text" :disabled="busy" :aria-label="t('tab.notes')" />
      <div v-if="error" role="alert">{{ error }}</div>
      <footer>
        <button class="btn btn-primary" :disabled="busy || !dirty || !title.trim()">{{ t('editor.save') }}</button>
        <button v-if="selected" type="button" class="btn btn-ghost" :disabled="busy" @click="update('DeleteNote')">{{ t('models.delete') }}</button>
      </footer>
    </form>
  </section>
</template>

<style scoped>
.notes { display:grid; grid-template-columns: minmax(140px,24%) 1fr; gap:20px; padding:20px 24px; flex:1; min-height:0; }
aside, form { display:flex; flex-direction:column; gap:10px; min-width:0; overflow:auto; }
aside button { flex-shrink:0; overflow-wrap:anywhere; white-space:normal; }
aside [aria-pressed=true] { color:#86efac; background:var(--brand-dim); }
input, textarea { padding:12px; border:1px solid var(--border); border-radius:8px; color:var(--fg); background:var(--bg-card); font:inherit; }
textarea { flex:1; min-height:100px; resize:none; line-height:1.6; }
footer { display:flex; gap:8px; }
[role=alert] { color:#f87171; }
</style>
