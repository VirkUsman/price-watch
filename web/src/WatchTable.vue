<script setup lang="ts">
import { onMounted } from "vue";

import type { WatchApi } from "../../app/src/watches.js";
import { useWatches } from "./useWatches.js";

const props = defineProps<{ api: WatchApi; locale?: string }>();

const { rows, loading, error, isEmpty, load, remove } = useWatches(
  props.api,
  props.locale ?? "en-GB",
);

onMounted(load);
</script>

<template>
  <section class="watches">
    <h2>Price watches</h2>

    <p v-if="loading" role="status">Loading</p>

    <!--
      Three states, not two. Loading, failed and empty say different
      things, and collapsing empty into "nothing here" during the first
      request reads as an answer rather than as a wait.
    -->
    <p v-else-if="error" role="alert" class="error">
      {{ error }}
      <button type="button" @click="load">Try again</button>
    </p>

    <p v-else-if="isEmpty">No watches yet.</p>

    <table v-else>
      <caption class="sr-only">
        Listings being watched, those whose price has fallen first
      </caption>
      <thead>
        <tr>
          <th scope="col">Listing</th>
          <th scope="col">Price when watched</th>
          <th scope="col">Status</th>
          <th scope="col"><span class="sr-only">Actions</span></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.id" :class="{ removing: row.removing }">
          <td>{{ row.listingId }}</td>
          <td>{{ row.price }}</td>
          <td>{{ row.dropped ? "Price has fallen" : "Watching" }}</td>
          <td>
            <button
              type="button"
              :disabled="row.removing"
              :aria-label="`Stop watching ${row.listingId}`"
              @click="remove(row.id)"
            >
              {{ row.removing ? "Removing" : "Remove" }}
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.watches {
  max-width: 48rem;
}

table {
  width: 100%;
  border-collapse: collapse;
}

th,
td {
  text-align: left;
  padding: 0.5rem 0.75rem;
  border-bottom: 1px solid #e4e4e7;
}

/*
  Opacity rather than removing the row, so the table does not jump under
  the pointer while a delete is in flight.
*/
.removing {
  opacity: 0.4;
}

button {
  min-height: 2.75rem;
  min-width: 5.5rem;
}

/* Visible to a screen reader and not on screen. */
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
  white-space: nowrap;
}
</style>
