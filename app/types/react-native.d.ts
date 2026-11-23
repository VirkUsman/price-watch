/**
 * A declaration for the handful of React Native components the screen
 * uses.
 *
 * React Native itself is not a dependency here, and that is deliberate.
 * Installing it so that CI can typecheck one screen file pulls in a
 * toolchain measured in hundreds of megabytes, for no coverage that the
 * tests do not already give: everything the screen decides lives in
 * WatchListModel, which is tested by running it.
 *
 * What this buys is that the screen is really compiled rather than left
 * out of the build and quietly rotting. It is a shim, it is honest about
 * being one, and the real app would delete it and import the real thing.
 */
declare module "react-native" {
  import type { ComponentType, ReactNode } from "react";

  export interface ViewStyle {
    [key: string]: string | number | undefined;
  }

  export interface ViewProps {
    style?: ViewStyle | ViewStyle[];
    children?: ReactNode;
    testID?: string;
  }

  export interface TextProps extends ViewProps {
    numberOfLines?: number;
  }

  export interface PressableProps extends ViewProps {
    onPress?: () => void;
    disabled?: boolean;
    accessibilityLabel?: string;
    accessibilityRole?: "button";
  }

  export interface FlatListProps<T> extends ViewProps {
    data: readonly T[];
    renderItem: (info: { item: T; index: number }) => ReactNode;
    keyExtractor?: (item: T, index: number) => string;
    refreshing?: boolean;
    onRefresh?: () => void;
    ListEmptyComponent?: ReactNode;
  }

  export const View: ComponentType<ViewProps>;
  export const Text: ComponentType<TextProps>;
  export const Pressable: ComponentType<PressableProps>;
  export const ActivityIndicator: ComponentType<ViewProps & { size?: "small" | "large" }>;
  export function FlatList<T>(props: FlatListProps<T>): ReactNode;

  export const StyleSheet: {
    create<T extends Record<string, ViewStyle>>(styles: T): T;
  };
}
