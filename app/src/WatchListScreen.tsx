import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ActivityIndicator,
  FlatList,
  Pressable,
  StyleSheet,
  Text,
  View,
} from "react-native";

import type { Watch } from "./contract.js";
import { describeWhen, formatMoney } from "./format.js";
import { WatchListModel, type ScreenState } from "./screen-state.js";
import type { WatchApi } from "./watches.js";

/**
 * The watch list, on a phone.
 *
 * The component holds no logic of its own. Everything it decides comes
 * from WatchListModel, which is a plain object and is tested by running
 * it rather than by rendering anything.
 */

export function WatchListScreen({ api }: { api: WatchApi }): JSX.Element {
  const model = useMemo(() => new WatchListModel(api), [api]);
  const [state, setState] = useState<ScreenState>(model.current());

  useEffect(() => {
    const unsubscribe = model.subscribe(setState);
    void model.load();
    // Unsubscribing matters more here than on the web: a screen left in
    // the navigation stack keeps its listener, and a model that outlives
    // it would set state on something that is gone.
    return unsubscribe;
  }, [model]);

  const onRefresh = useCallback(() => void model.load(), [model]);
  const onRemove = useCallback(
    (id: string) => {
      // The model puts the row back if this fails, so the screen does
      // not have to. Swallowed here because the row reappearing is the
      // message.
      void model.remove(id).catch(() => undefined);
    },
    [model],
  );

  if (state.status === "loading") {
    return (
      <View style={styles.centre} testID="loading">
        <ActivityIndicator size="large" />
      </View>
    );
  }

  if (state.status === "failed") {
    return (
      <View style={styles.centre} testID="failed">
        <Text style={styles.error}>{state.message}</Text>
        {state.retryable ? (
          <Pressable onPress={onRefresh} accessibilityRole="button" style={styles.button}>
            <Text style={styles.buttonText}>Try again</Text>
          </Pressable>
        ) : null}
      </View>
    );
  }

  // Empty and failed are different screens. One offers a way to start
  // and the other offers a way to retry, and showing the retry on an
  // empty list tells somebody their watches failed to load when they
  // simply have none.
  if (state.status === "empty") {
    return (
      <View style={styles.centre} testID="empty">
        <Text style={styles.title}>No watches yet</Text>
        <Text style={styles.subtitle}>
          Watch a listing and you will be told when the price falls.
        </Text>
      </View>
    );
  }

  return (
    <FlatList<Watch>
      testID="list"
      data={state.watches}
      keyExtractor={(w) => w.id}
      refreshing={false}
      onRefresh={onRefresh}
      renderItem={({ item }) => (
        <WatchRow
          watch={item}
          removing={state.removing.has(item.id)}
          onRemove={() => onRemove(item.id)}
        />
      )}
    />
  );
}

function WatchRow({
  watch,
  removing,
  onRemove,
}: {
  watch: Watch;
  removing: boolean;
  onRemove: () => void;
}): JSX.Element {
  const dropped = watch.notified_at !== null;

  return (
    <View style={[styles.row, removing ? styles.rowRemoving : {}]}>
      <View style={styles.rowText}>
        <Text numberOfLines={1} style={styles.rowTitle}>
          {watch.listing_id}
        </Text>
        <Text style={styles.rowMeta}>
          {formatMoney(watch.price_at_watch)} when you started watching,{" "}
          {describeWhen(watch.created_at)}
        </Text>
        {dropped ? <Text style={styles.dropped}>The price has fallen</Text> : null}
      </View>

      <Pressable
        onPress={onRemove}
        disabled={removing}
        accessibilityRole="button"
        // Named rather than left as "Remove", because a screen reader
        // reading eleven buttons all called Remove is a list nobody can
        // use.
        accessibilityLabel={`Stop watching ${watch.listing_id}`}
        style={styles.remove}
      >
        <Text style={styles.removeText}>{removing ? "Removing" : "Remove"}</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  centre: { flex: 1, alignItems: "center", justifyContent: "center", padding: 24 },
  title: { fontSize: 18, fontWeight: "600", marginBottom: 8 },
  subtitle: { fontSize: 14, opacity: 0.7, textAlign: "center" },
  error: { fontSize: 14, marginBottom: 16, textAlign: "center" },
  button: { paddingVertical: 10, paddingHorizontal: 20, borderRadius: 8, borderWidth: 1 },
  buttonText: { fontSize: 14 },

  row: { flexDirection: "row", alignItems: "center", padding: 16, gap: 12 },
  // Opacity rather than removing the row, so the list does not jump
  // under a thumb that is still on the screen.
  rowRemoving: { opacity: 0.4 },
  rowText: { flex: 1 },
  rowTitle: { fontSize: 15, fontWeight: "500" },
  rowMeta: { fontSize: 13, opacity: 0.7, marginTop: 2 },
  dropped: { fontSize: 13, marginTop: 4, fontWeight: "600" },

  // 44 points, which is the smallest a touch target can be and still be
  // hit reliably.
  remove: { minWidth: 88, minHeight: 44, alignItems: "center", justifyContent: "center" },
  removeText: { fontSize: 14 },
});
